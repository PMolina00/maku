package solicitud_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	aprClave = "clave-secreta-123"
	aprURL   = "http://radarr.interno:7878"
)

// aprAlmacen is an in-memory store with requests by id.
type aprAlmacen struct {
	sols map[int64]store.Solicitud
	sig  int64
}

func nuevoAprAlmacen(xs ...store.Solicitud) *aprAlmacen {
	a := &aprAlmacen{sols: map[int64]store.Solicitud{}, sig: 100}
	for _, x := range xs {
		a.sols[x.ID] = x
	}
	return a
}

func (a *aprAlmacen) CrearSolicitud(x store.Solicitud) (int64, error) {
	a.sig++
	x.ID = a.sig
	a.sols[x.ID] = x
	return x.ID, nil
}
func (a *aprAlmacen) SolicitudPorID(id int64) (store.Solicitud, bool, error) {
	x, ok := a.sols[id]
	return x, ok, nil
}
func (a *aprAlmacen) SolicitudActiva(string, int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, nil
}
func (a *aprAlmacen) SolicitudesPorEstado(...string) ([]store.Solicitud, error) { return nil, nil }
func (a *aprAlmacen) CambiarEstadoSolicitud(id int64, estado, motivo string) error {
	x, ok := a.sols[id]
	if !ok {
		return errors.New("does not exist")
	}
	x.Estado, x.Motivo = estado, motivo
	a.sols[id] = x
	return nil
}
func (a *aprAlmacen) TituloPorTMDB(string, int64) (int64, bool, error) { return 0, false, nil }

type aprCatalogo struct {
	tvdb  int64
	llams int
}

func (c *aprCatalogo) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{Titulo: "Título", Anio: 2020}, nil
}
func (c *aprCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	c.llams++
	return "tt1", c.tvdb, nil
}

type aprAgregador struct {
	ids []int64
	err error
}

func (a *aprAgregador) Agregar(_ context.Context, id int64) error {
	a.ids = append(a.ids, id)
	return a.err
}
func (a *aprAgregador) Comprobar(context.Context) error { return nil }

type aprEntorno struct {
	st             *aprAlmacen
	cat            *aprCatalogo
	radarr, sonarr *aprAgregador
	s              *solicitud.Servicio
}

func aprMontar(tvdb int64, errRadarr, errSonarr error, xs ...store.Solicitud) aprEntorno {
	e := aprEntorno{
		st:     nuevoAprAlmacen(xs...),
		cat:    &aprCatalogo{tvdb: tvdb},
		radarr: &aprAgregador{err: errRadarr},
		sonarr: &aprAgregador{err: errSonarr},
	}
	e.s = solicitud.Nuevo(e.st, e.cat, e.radarr, e.sonarr)
	return e
}

func aprSol(id int64, kind, estado string) store.Solicitud {
	return store.Solicitud{ID: id, CuentaID: 3, Kind: kind, TMDBID: 438631, Titulo: "Título", Anio: 2020, Estado: estado, Motivo: "previo"}
}

// target by kind, allowed source statuses and series without a TVDB id.
func TestAceptacionAprobarDestino(t *testing.T) {
	casos := []struct {
		nombre                 string
		kind, estado           string
		tvdb                   int64
		wantErr                bool
		wantRadarr, wantSonarr []int64
		wantEstado, wantMotivo string
		wantIDsExt             int
	}{
		{nombre: "pending movie", kind: "movie", estado: "pendiente", wantRadarr: []int64{438631}, wantEstado: "enviada"},
		{nombre: "failed movie", kind: "movie", estado: "fallida", wantRadarr: []int64{438631}, wantEstado: "enviada"},
		{nombre: "serie pendiente", kind: "show", estado: "pendiente", tvdb: 777, wantSonarr: []int64{777}, wantEstado: "enviada", wantIDsExt: 1},
		{nombre: "serie fallida", kind: "show", estado: "fallida", tvdb: 777, wantSonarr: []int64{777}, wantEstado: "enviada", wantIDsExt: 1},
		{nombre: "series without TVDB", kind: "show", estado: "pendiente", tvdb: 0, wantErr: true, wantEstado: "fallida",
			wantMotivo: "TMDB has no TVDB id for this series", wantIDsExt: 1},
		{nombre: "sent is rejected", kind: "movie", estado: "enviada", wantErr: true, wantEstado: "enviada", wantMotivo: "previo"},
		{nombre: "rejected is rejected", kind: "show", estado: "rechazada", tvdb: 777, wantErr: true, wantEstado: "rechazada", wantMotivo: "previo"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := aprMontar(c.tvdb, nil, nil, aprSol(1, c.kind, c.estado))
			err := e.s.Aprobar(context.Background(), 1)
			if (err != nil) != c.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, c.wantErr)
			}
			if fmt.Sprint(e.radarr.ids) != fmt.Sprint(c.wantRadarr) {
				t.Fatalf("Radarr calls = %v, want %v", e.radarr.ids, c.wantRadarr)
			}
			if fmt.Sprint(e.sonarr.ids) != fmt.Sprint(c.wantSonarr) {
				t.Fatalf("Sonarr calls = %v, want %v", e.sonarr.ids, c.wantSonarr)
			}
			if e.cat.llams != c.wantIDsExt {
				t.Fatalf("IDsExternos calls = %d, want %d", e.cat.llams, c.wantIDsExt)
			}
			got := e.st.sols[1]
			if got.Estado != c.wantEstado {
				t.Fatalf("status = %q, want %q", got.Estado, c.wantEstado)
			}
			if c.wantMotivo != "" && got.Motivo != c.wantMotivo {
				t.Fatalf("reason = %q, want %q", got.Motivo, c.wantMotivo)
			}
		})
	}
}

// success, ErrYaExiste (also wrapped) and other errors without leaking secrets.
func TestAceptacionAprobarResultadoEnvio(t *testing.T) {
	casos := []struct {
		nombre     string
		err        error
		wantErr    bool
		wantEstado string
	}{
		{"success", nil, false, "enviada"},
		{"already exists", arr.ErrYaExiste, false, "enviada"},
		{"wrapped already exists", fmt.Errorf("adding: %w", arr.ErrYaExiste), false, "enviada"},
		{"other error", fmt.Errorf("POST %s/api/v3/movie?apikey=%s: failure 500", aprURL, aprClave), true, "fallida"},
	}
	for _, kind := range []string{"movie", "show"} {
		for _, c := range casos {
			t.Run(kind+" "+c.nombre, func(t *testing.T) {
				e := aprMontar(777, c.err, c.err, aprSol(1, kind, "pendiente"))
				err := e.s.Aprobar(context.Background(), 1)
				if (err != nil) != c.wantErr {
					t.Fatalf("error = %v, wantErr = %v", err, c.wantErr)
				}
				got := e.st.sols[1]
				if got.Estado != c.wantEstado {
					t.Fatalf("status = %q, want %q", got.Estado, c.wantEstado)
				}
				if c.wantErr {
					if got.Motivo == "" || got.Motivo == "previo" {
						t.Fatalf("reason not stored: %q", got.Motivo)
					}
					if strings.Contains(got.Motivo, aprClave) || strings.Contains(got.Motivo, aprURL) {
						t.Fatalf("the reason leaks key or URL: %q", got.Motivo)
					}
				}
			})
		}
	}
}

// Pedir auto-approves with AutoAprobar or the admin role; otherwise it stays pending without calling targets.
func TestAceptacionPedirAutoAprobar(t *testing.T) {
	casos := []struct {
		nombre     string
		cuenta     store.Cuenta
		kind       string
		errDestino error
		wantEstado string
		wantLlams  int
	}{
		{"AutoAprobar movie", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true, AutoAprobar: true}, "movie", nil, "enviada", 1},
		{"AutoAprobar serie", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true, AutoAprobar: true}, "show", nil, "enviada", 1},
		{"admin without checkbox", store.Cuenta{ID: 1, Rol: "admin"}, "movie", nil, "enviada", 1},
		{"AutoAprobar with failure", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true, AutoAprobar: true}, "movie", errors.New("down"), "fallida", 1},
		{"normal user movie", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true}, "movie", nil, "pendiente", 0},
		{"usuario normal serie", store.Cuenta{ID: 3, Rol: "usuario", Solicitar: true}, "show", nil, "pendiente", 0},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := aprMontar(777, c.errDestino, c.errDestino)
			// On send failure Pedir may or may not propagate the error: only the status matters.
			x, err := e.s.Pedir(context.Background(), c.cuenta, c.kind, 438631)
			if c.wantEstado == "pendiente" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if c.errDestino == nil && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if x.Estado != c.wantEstado {
				t.Fatalf("returned status = %q, want %q", x.Estado, c.wantEstado)
			}
			if llams := len(e.radarr.ids) + len(e.sonarr.ids); llams != c.wantLlams {
				t.Fatalf("target calls = %d, want %d", llams, c.wantLlams)
			}
		})
	}
}

// Rechazar only from pending, and stores the reason.
func TestAceptacionRechazar(t *testing.T) {
	casos := []struct {
		nombre     string
		estado     string
		wantErr    bool
		wantEstado string
		wantMotivo string
	}{
		{"pendiente", "pendiente", false, "rechazada", "motivo X"},
		{"enviada", "enviada", true, "enviada", "previo"},
		{"fallida", "fallida", true, "fallida", "previo"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := aprMontar(777, nil, nil, aprSol(1, "movie", c.estado))
			err := e.s.Rechazar(context.Background(), 1, "motivo X")
			if (err != nil) != c.wantErr {
				t.Fatalf("error = %v, wantErr = %v", err, c.wantErr)
			}
			got := e.st.sols[1]
			if got.Estado != c.wantEstado || got.Motivo != c.wantMotivo {
				t.Fatalf("status/reason = %q/%q, want %q/%q", got.Estado, got.Motivo, c.wantEstado, c.wantMotivo)
			}
			if len(e.radarr.ids)+len(e.sonarr.ids) != 0 {
				t.Fatalf("Rechazar must not call targets")
			}
		})
	}
}

// the real implementations satisfy the interfaces, including IDsExternos.
var _ interface {
	IDsExternos(ctx context.Context, kind string, id int64) (string, int64, error)
} = solicitud.Catalogo(nil)
