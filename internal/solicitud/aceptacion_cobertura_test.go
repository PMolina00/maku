package solicitud_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// CA-1: el store real cumple el contrato nuevo.
var _ solicitud.AlmacenTemporadas = (*store.Store)(nil)

const cobSerie = int64(4242)

// cobCatalogo es el doble de TMDB.
type cobCatalogo struct{}

func (cobCatalogo) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{Titulo: "Serie X", Anio: 2020, PosterPath: "/x.jpg"}, nil
}
func (cobCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 777, nil
}

// cobSonarr es el doble de Sonarr con AgregarTemporadas.
type cobSonarr struct {
	llamadas   int
	temporadas []int
}

func (*cobSonarr) Agregar(context.Context, int64) error { return nil }
func (*cobSonarr) Comprobar(context.Context) error      { return nil }
func (d *cobSonarr) AgregarTemporadas(_ context.Context, _ int64, t []int) error {
	d.llamadas++
	d.temporadas = t
	return nil
}

// cobSoloAlmacen solo implementa Almacen (el interfaz nil embebido nunca se llama).
type cobSoloAlmacen struct{ solicitud.Almacen }

// cobRepetida hace que CrearSolicitud falle con ErrSolicitudRepetida envuelto.
type cobRepetida struct{ *store.Store }

func (cobRepetida) CrearSolicitud(store.Solicitud) (int64, error) {
	return 0, fmt.Errorf("crear: %w", store.ErrSolicitudRepetida)
}

// cobEntorno monta una base real con la serie y una cuenta por tipo.
type cobEntorno struct {
	st                       *store.Store
	sonarr                   *cobSonarr
	svc                      *solicitud.Servicio
	sinPermiso, normal, auto store.Cuenta
	admin                    store.Cuenta
}

func cobNuevo(t *testing.T, enBiblioteca ...int) *cobEntorno {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "cob.db"))
	if err != nil {
		t.Fatal(err)
	}
	e := &cobEntorno{st: st, sonarr: &cobSonarr{}}
	mk := func(c store.Cuenta) store.Cuenta {
		c.Hash, c.Activa, c.Creada = "x", true, time.Now().Unix()
		id, err := st.CrearCuenta(c)
		if err != nil {
			t.Fatal(err)
		}
		c.ID = id
		return c
	}
	e.sinPermiso = mk(store.Cuenta{Usuario: "a", Rol: "usuario"})
	e.normal = mk(store.Cuenta{Usuario: "b", Rol: "usuario", Solicitar: true})
	e.auto = mk(store.Cuenta{Usuario: "c", Rol: "usuario", Solicitar: true, AutoAprobar: true})
	e.admin = mk(store.Cuenta{Usuario: "d", Rol: "admin"})

	lib, err := st.InsertarLibrary(store.Library{Kind: "show", Root: "/series"})
	if err != nil {
		t.Fatal(err)
	}
	tid, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie X", Year: 2020})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: tid, TmdbID: cobSerie, Titulo: "Serie X"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, n := range enBiblioteca {
		sid, err := st.InsertarSeason(store.Season{TitleID: tid, Number: int64(n)})
		if err != nil {
			t.Fatal(err)
		}
		eid, err := st.InsertarEpisode(store.Episode{SeasonID: sid, Number: 1, Name: "ep"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.InsertarFile(store.File{EpisodeID: eid, Path: fmt.Sprintf("/series/x/t%d.mkv", n), Size: 1, Mtime: 1, Container: "mkv"}); err != nil {
			t.Fatal(err)
		}
	}
	e.svc = solicitud.Nuevo(st, cobCatalogo{}, nil, e.sonarr)
	return e
}

func (e *cobEntorno) solicitar(t *testing.T, c store.Cuenta, estado string, temporadas []int) {
	t.Helper()
	if _, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: c.ID, Kind: "show", TMDBID: cobSerie, Titulo: "Serie X",
		Estado: estado, Temporadas: temporadas}); err != nil {
		t.Fatal(err)
	}
}

func (e *cobEntorno) total(t *testing.T) int {
	t.Helper()
	l, err := e.st.SolicitudesActivas("show", cobSerie)
	if err != nil {
		t.Fatal(err)
	}
	return len(l)
}

// CA-1: Cobertura.
func TestAceptacionCobertura(t *testing.T) {
	t.Run("biblioteca gana a solicitud", func(t *testing.T) {
		e := cobNuevo(t, 2)
		e.solicitar(t, e.normal, "pendiente", []int{1, 2})
		c, err := e.svc.Cobertura(cobSerie)
		if err != nil {
			t.Fatal(err)
		}
		if c.SerieEntera || !reflect.DeepEqual(c.Temporadas, map[int]string{1: "pendiente", 2: "biblioteca"}) {
			t.Fatalf("cobertura = %+v", c)
		}
	})
	t.Run("serie entera", func(t *testing.T) {
		e := cobNuevo(t)
		e.solicitar(t, e.normal, "enviada", nil)
		c, err := e.svc.Cobertura(cobSerie)
		if err != nil {
			t.Fatal(err)
		}
		if !c.SerieEntera || c.EstadoSerie != "enviada" {
			t.Fatalf("cobertura = %+v", c)
		}
	})
	t.Run("almacén sin AlmacenTemporadas", func(t *testing.T) {
		s := solicitud.Nuevo(cobSoloAlmacen{}, cobCatalogo{}, nil, &cobSonarr{})
		_, err := s.Cobertura(cobSerie)
		if err == nil || !strings.Contains(err.Error(), "AlmacenTemporadas") {
			t.Fatalf("error = %v", err)
		}
	})
}

// CA-2: orden de errores y ninguna solicitud creada.
func TestAceptacionPedirTemporadasOrden(t *testing.T) {
	casos := []struct {
		nombre     string
		sinSonarr  bool
		cuenta     func(*cobEntorno) store.Cuenta
		temporadas []int
		quiere     error
	}{
		{"sin permiso aunque falte Sonarr y lista vacía", true, func(e *cobEntorno) store.Cuenta { return e.sinPermiso }, []int{}, solicitud.ErrSinPermiso},
		{"sin Sonarr aunque lista inválida", true, func(e *cobEntorno) store.Cuenta { return e.normal }, []int{-1}, solicitud.ErrSinDestino},
		{"lista vacía", false, func(e *cobEntorno) store.Cuenta { return e.normal }, []int{}, solicitud.ErrSinTemporadas},
		{"con negativo", false, func(e *cobEntorno) store.Cuenta { return e.normal }, []int{1, -1}, solicitud.ErrSinTemporadas},
	}
	for _, c := range casos {
		t.Run("CA-2 "+c.nombre, func(t *testing.T) {
			e := cobNuevo(t)
			svc := e.svc
			if c.sinSonarr {
				svc = solicitud.Nuevo(e.st, cobCatalogo{}, nil, nil)
			}
			_, err := svc.PedirTemporadas(context.Background(), c.cuenta(e), cobSerie, c.temporadas)
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, quería %v", err, c.quiere)
			}
			if n := e.total(t); n != 0 {
				t.Fatalf("no debía crear solicitud, hay %d", n)
			}
		})
	}
}

// CA-3: temporadas ya cubiertas.
func TestAceptacionPedirTemporadasCubiertas(t *testing.T) {
	casos := []struct {
		nombre     string
		entera     bool
		temporadas []int
		quiere     error
	}{
		{"todas en biblioteca", false, []int{2}, solicitud.ErrYaDisponible},
		{"solicitada y biblioteca", false, []int{1, 2}, solicitud.ErrYaSolicitada},
		{"serie entera solicitada", true, []int{5}, solicitud.ErrYaSolicitada},
	}
	for _, c := range casos {
		t.Run("CA-3 "+c.nombre, func(t *testing.T) {
			e := cobNuevo(t, 2)
			if c.entera {
				e.solicitar(t, e.normal, "pendiente", nil)
			} else {
				e.solicitar(t, e.normal, "pendiente", []int{1})
			}
			antes := e.total(t)
			_, err := e.svc.PedirTemporadas(context.Background(), e.normal, cobSerie, c.temporadas)
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, quería %v", err, c.quiere)
			}
			if e.total(t) != antes {
				t.Fatalf("no debía crear solicitud nueva")
			}
		})
	}
}

// CA-4: crea solo las que faltan; aprobación automática o admin.
func TestAceptacionPedirTemporadasCrea(t *testing.T) {
	casos := []struct {
		nombre string
		cuenta func(*cobEntorno) store.Cuenta
		estado string
		envios int
	}{
		{"usuario normal", func(e *cobEntorno) store.Cuenta { return e.normal }, "pendiente", 0},
		{"auto_aprobar", func(e *cobEntorno) store.Cuenta { return e.auto }, "enviada", 1},
		{"admin", func(e *cobEntorno) store.Cuenta { return e.admin }, "enviada", 1},
	}
	for _, c := range casos {
		t.Run("CA-4 "+c.nombre, func(t *testing.T) {
			e := cobNuevo(t, 2)
			e.solicitar(t, e.sinPermiso, "pendiente", []int{1})
			x, err := e.svc.PedirTemporadas(context.Background(), c.cuenta(e), cobSerie, []int{1, 2, 3})
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if x.Kind != "show" || x.Estado != c.estado || x.TMDBID != cobSerie || !reflect.DeepEqual(x.Temporadas, []int{3}) ||
				x.Titulo != "Serie X" || x.Anio != 2020 || x.Poster != "/x.jpg" {
				t.Fatalf("solicitud inesperada: %+v", x)
			}
			if e.sonarr.llamadas != c.envios {
				t.Fatalf("llamadas a Sonarr = %d, quería %d", e.sonarr.llamadas, c.envios)
			}
			if c.envios == 1 && !reflect.DeepEqual(e.sonarr.temporadas, []int{3}) {
				t.Fatalf("Sonarr recibió %v", e.sonarr.temporadas)
			}
		})
	}
}

// CA-5: ErrSolicitudRepetida de CrearSolicitud se traduce a ErrYaSolicitada.
func TestAceptacionPedirTemporadasRepetida(t *testing.T) {
	e := cobNuevo(t)
	s := solicitud.Nuevo(cobRepetida{e.st}, cobCatalogo{}, nil, e.sonarr)
	_, err := s.PedirTemporadas(context.Background(), e.normal, cobSerie, []int{1})
	if !errors.Is(err, solicitud.ErrYaSolicitada) {
		t.Fatalf("error = %v, quería ErrYaSolicitada", err)
	}
}

// fichaCatalogo es un doble de TMDB que además da la ficha con sus temporadas.
type fichaCatalogo struct {
	cobCatalogo
	temporadas []int
	err        error
}

func (d fichaCatalogo) Ficha(_ context.Context, kind string, id int64) (meta.Ficha, error) {
	if d.err != nil {
		return meta.Ficha{}, d.err
	}
	f := meta.Ficha{Kind: kind, ID: id, Titulo: "Serie F", Anio: 2021, Poster: "/f.jpg"}
	for _, n := range d.temporadas {
		f.Temporadas = append(f.Temporadas, meta.TemporadaFicha{Numero: n})
	}
	return f, nil
}

// D3: las temporadas pedidas se validan contra la ficha de TMDB.
func TestPedirTemporadasValidaContraFicha(t *testing.T) {
	boom := errors.New("TMDB caído")
	casos := []struct {
		nombre     string
		cat        fichaCatalogo
		temporadas []int
		quiere     error
	}{
		{"inexistente", fichaCatalogo{temporadas: []int{0, 1, 2}}, []int{99}, solicitud.ErrTemporadaInexistente},
		{"una existe y otra no", fichaCatalogo{temporadas: []int{0, 1, 2}}, []int{1, 99}, solicitud.ErrTemporadaInexistente},
		{"TMDB no responde", fichaCatalogo{err: boom}, []int{1}, boom},
		{"existentes", fichaCatalogo{temporadas: []int{0, 1, 2}}, []int{0, 2}, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := cobNuevo(t)
			svc := solicitud.Nuevo(e.st, c.cat, nil, e.sonarr)
			x, err := svc.PedirTemporadas(context.Background(), e.normal, cobSerie, c.temporadas)
			if c.quiere != nil {
				if !errors.Is(err, c.quiere) {
					t.Fatalf("error = %v, quería %v", err, c.quiere)
				}
				if n := e.total(t); n != 0 {
					t.Fatalf("no debía crear solicitud, hay %d", n)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(x.Temporadas, c.temporadas) || x.Titulo != "Serie F" || x.Anio != 2021 || x.Poster != "/f.jpg" {
				t.Fatalf("solicitud %+v, error %v", x, err)
			}
		})
	}
}
