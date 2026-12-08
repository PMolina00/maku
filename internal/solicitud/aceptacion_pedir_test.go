package solicitud_test

import (
	"context"
	"errors"
	"testing"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// CA-1: las implementaciones reales cumplen las interfaces del paquete.
var (
	_ solicitud.Almacen   = (*store.Store)(nil)
	_ solicitud.Catalogo  = (*meta.Cliente)(nil)
	_ solicitud.Agregador = (*arr.Radarr)(nil)
	_ solicitud.Agregador = (*arr.Sonarr)(nil)
)

type acpAlmacen struct {
	enBiblioteca bool
	activa       bool
	creadas      []store.Solicitud
}

func (a *acpAlmacen) CrearSolicitud(x store.Solicitud) (int64, error) {
	a.creadas = append(a.creadas, x)
	return 1, nil
}
func (a *acpAlmacen) SolicitudPorID(int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, nil
}
func (a *acpAlmacen) SolicitudActiva(string, int64) (store.Solicitud, bool, error) {
	return store.Solicitud{ID: 9}, a.activa, nil
}
func (a *acpAlmacen) SolicitudesPorEstado(...string) ([]store.Solicitud, error) { return nil, nil }
func (a *acpAlmacen) CambiarEstadoSolicitud(int64, string, string) error        { return nil }
func (a *acpAlmacen) TituloPorTMDB(string, int64) (int64, bool, error) {
	return 5, a.enBiblioteca, nil
}

type acpCatalogo struct {
	meta store.Meta
	err  error
}

func (c acpCatalogo) Detalle(context.Context, string, int64) (store.Meta, error) {
	return c.meta, c.err
}

func (c acpCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

type acpAgregador struct {
	llamadas int
	err      error
}

func (a *acpAgregador) Agregar(context.Context, int64) error { a.llamadas++; return a.err }
func (a *acpAgregador) Comprobar(context.Context) error      { return nil }

var acpDune = store.Meta{Titulo: "Dune", Anio: 2021, PosterPath: "/p.jpg"}

// CA-2 y CA-3: rechazos, admin sin casilla y prioridad entre rechazos.
func TestAceptacionPedirRechazos(t *testing.T) {
	usuario := store.Cuenta{ID: 3, Rol: "usuario"}
	conPermiso := store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true}
	admin := store.Cuenta{ID: 1, Rol: "admin"}
	casos := []struct {
		nombre       string
		cuenta       store.Cuenta
		sinRadarr    bool
		enBiblioteca bool
		activa       bool
		quiere       error // nil: no debe ser ErrSinPermiso
		noEs         error
	}{
		{nombre: "CA-2 sin permiso", cuenta: usuario, quiere: solicitud.ErrSinPermiso},
		{nombre: "CA-2 admin sin casilla", cuenta: admin, sinRadarr: true, noEs: solicitud.ErrSinPermiso, quiere: solicitud.ErrSinDestino},
		{nombre: "CA-2 sin destino", cuenta: conPermiso, sinRadarr: true, quiere: solicitud.ErrSinDestino},
		{nombre: "CA-2 ya disponible", cuenta: conPermiso, enBiblioteca: true, quiere: solicitud.ErrYaDisponible},
		{nombre: "CA-2 ya solicitada", cuenta: conPermiso, activa: true, quiere: solicitud.ErrYaSolicitada},
		{nombre: "CA-3 permiso antes que destino", cuenta: usuario, sinRadarr: true, quiere: solicitud.ErrSinPermiso},
		{nombre: "CA-3 destino antes que disponible", cuenta: conPermiso, sinRadarr: true, enBiblioteca: true, activa: true, quiere: solicitud.ErrSinDestino},
		{nombre: "CA-3 disponible antes que solicitada", cuenta: conPermiso, enBiblioteca: true, activa: true, quiere: solicitud.ErrYaDisponible},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			st := &acpAlmacen{enBiblioteca: c.enBiblioteca, activa: c.activa}
			var radarr solicitud.Agregador = &acpAgregador{}
			if c.sinRadarr {
				radarr = nil
			}
			s := solicitud.Nuevo(st, acpCatalogo{meta: acpDune}, radarr, &acpAgregador{})
			_, err := s.Pedir(context.Background(), c.cuenta, "movie", 438631)
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, quería %v", err, c.quiere)
			}
			if c.noEs != nil && errors.Is(err, c.noEs) {
				t.Fatalf("no debía ser %v", c.noEs)
			}
			if len(st.creadas) != 0 {
				t.Fatalf("no debía crear solicitud, creó %d", len(st.creadas))
			}
		})
	}
}

// CA-4: caso feliz y error de Detalle; nunca se llama a Agregar.
func TestAceptacionPedirCrea(t *testing.T) {
	cuenta := store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true}

	t.Run("feliz", func(t *testing.T) {
		st := &acpAlmacen{}
		radarr := &acpAgregador{}
		s := solicitud.Nuevo(st, acpCatalogo{meta: acpDune}, radarr, &acpAgregador{})
		x, err := s.Pedir(context.Background(), cuenta, "movie", 438631)
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if len(st.creadas) != 1 {
			t.Fatalf("CrearSolicitud llamadas = %d, quería 1", len(st.creadas))
		}
		if x.Estado != "pendiente" || x.Kind != "movie" || x.TMDBID != 438631 || x.CuentaID != 3 ||
			x.Titulo != "Dune" || x.Anio != 2021 || x.Poster != "/p.jpg" {
			t.Fatalf("solicitud inesperada: %+v", x)
		}
		if radarr.llamadas != 0 {
			t.Fatalf("no debía llamar a Agregar")
		}
	})

	t.Run("error de Detalle", func(t *testing.T) {
		st := &acpAlmacen{}
		radarr := &acpAgregador{}
		fallo := errors.New("tmdb caído")
		s := solicitud.Nuevo(st, acpCatalogo{err: fallo}, radarr, &acpAgregador{})
		_, err := s.Pedir(context.Background(), cuenta, "movie", 438631)
		if !errors.Is(err, fallo) {
			t.Fatalf("error = %v, quería %v", err, fallo)
		}
		if len(st.creadas) != 0 || radarr.llamadas != 0 {
			t.Fatalf("no debía crear ni agregar")
		}
	})
}

// pedAlmacen guarda las solicitudes creadas para poder releerlas.
type pedAlmacen struct {
	acpAlmacen
	sols map[int64]store.Solicitud
}

func (a *pedAlmacen) CrearSolicitud(x store.Solicitud) (int64, error) {
	x.ID = int64(len(a.sols) + 1)
	a.sols[x.ID] = x
	return x.ID, nil
}

func (a *pedAlmacen) SolicitudPorID(id int64) (store.Solicitud, bool, error) {
	x, ok := a.sols[id]
	return x, ok, nil
}

func (a *pedAlmacen) CambiarEstadoSolicitud(id int64, estado, motivo string) error {
	x := a.sols[id]
	x.Estado, x.Motivo = estado, motivo
	a.sols[id] = x
	return nil
}

// CA-3 y CA-5: auto-aprobación en Pedir.
func TestAceptacionPedirAutoAprobacion(t *testing.T) {
	casos := []struct {
		nombre     string
		cuenta     store.Cuenta
		wantEstado string
		wantLlams  int
	}{
		{"AutoAprobar", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true, AutoAprobar: true}, "enviada", 1},
		{"admin sin casilla", store.Cuenta{ID: 1, Rol: "admin"}, "enviada", 1},
		{"usuario normal", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true}, "pendiente", 0},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			st := &pedAlmacen{sols: map[int64]store.Solicitud{}}
			radarr, sonarr := &acpAgregador{}, &acpAgregador{}
			s := solicitud.Nuevo(st, acpCatalogo{meta: acpDune}, radarr, sonarr)
			x, err := s.Pedir(context.Background(), c.cuenta, "movie", 438631)
			if err != nil {
				t.Fatalf("error inesperado: %v", err)
			}
			if x.Estado != c.wantEstado {
				t.Fatalf("estado = %q, quería %q", x.Estado, c.wantEstado)
			}
			if llams := radarr.llamadas + sonarr.llamadas; llams != c.wantLlams {
				t.Fatalf("llamadas a destinos = %d, quería %d", llams, c.wantLlams)
			}
		})
	}
}

// CA-5: Disponibilidad según destino configurado.
func TestAceptacionDisponibilidad(t *testing.T) {
	casos := []struct {
		nombre         string
		kind           string
		radarr, sonarr bool
		quiere         bool
	}{
		{"película con radarr", "movie", true, false, true},
		{"película sin radarr", "movie", false, true, false},
		{"serie con sonarr", "show", false, true, true},
		{"serie sin sonarr", "show", true, false, false},
		{"kind desconocido", "otro", true, true, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			var radarr, sonarr solicitud.Agregador
			if c.radarr {
				radarr = &acpAgregador{}
			}
			if c.sonarr {
				sonarr = &acpAgregador{}
			}
			s := solicitud.Nuevo(&acpAlmacen{}, acpCatalogo{}, radarr, sonarr)
			if got := s.Disponibilidad(c.kind); got != c.quiere {
				t.Fatalf("Disponibilidad(%q) = %v, quería %v", c.kind, got, c.quiere)
			}
		})
	}
}
