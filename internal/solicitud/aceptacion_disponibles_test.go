package solicitud_test

import (
	"context"
	"errors"
	"testing"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// dispAlmacen is an in-memory store with requests and identified library titles.
type dispAlmacen struct {
	sols    map[int64]store.Solicitud
	titulos map[string]bool // "kind:tmdbID" of the identified titles
	errList error
	errBib  error
	errCamb error
}

func dispClave(kind string, tmdbID int64) string {
	return kind + ":" + string(rune('0'+tmdbID/100)) // 100 -> "1", 200 -> "2"
}

func (a *dispAlmacen) CrearSolicitud(store.Solicitud) (int64, error) { return 0, nil }
func (a *dispAlmacen) SolicitudPorID(id int64) (store.Solicitud, bool, error) {
	x, ok := a.sols[id]
	return x, ok, nil
}
func (a *dispAlmacen) SolicitudActiva(string, int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, nil
}
func (a *dispAlmacen) SolicitudesPorEstado(estados ...string) ([]store.Solicitud, error) {
	if a.errList != nil {
		return nil, a.errList
	}
	var out []store.Solicitud
	for _, x := range a.sols {
		for _, e := range estados {
			if x.Estado == e {
				out = append(out, x)
			}
		}
	}
	return out, nil
}
func (a *dispAlmacen) CambiarEstadoSolicitud(id int64, estado, motivo string) error {
	if a.errCamb != nil {
		return a.errCamb
	}
	x := a.sols[id]
	x.Estado, x.Motivo = estado, motivo
	a.sols[id] = x
	return nil
}
func (a *dispAlmacen) TituloPorTMDB(kind string, tmdbID int64) (int64, bool, error) {
	if a.errBib != nil {
		return 0, false, a.errBib
	}
	return 1, a.titulos[dispClave(kind, tmdbID)], nil
}

type dispCatalogo struct{}

func (dispCatalogo) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{}, nil
}
func (dispCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

// dispMontar builds the scenario: A, B, C sent, D in another status, and the library with movie 100.
func dispMontar() (*dispAlmacen, *solicitud.Servicio) {
	st := &dispAlmacen{
		sols: map[int64]store.Solicitud{
			1: {ID: 1, Kind: "movie", TMDBID: 100, Estado: "enviada"},   // A
			2: {ID: 2, Kind: "show", TMDBID: 100, Estado: "enviada"},    // B
			3: {ID: 3, Kind: "movie", TMDBID: 200, Estado: "enviada"},   // C
			4: {ID: 4, Kind: "movie", TMDBID: 100, Estado: "pendiente"}, // D
		},
		titulos: map[string]bool{dispClave("movie", 100): true},
	}
	return st, solicitud.Nuevo(st, dispCatalogo{}, nil, nil)
}

func dispEstados(st *dispAlmacen) map[int64]string {
	m := map[int64]string{}
	for id, x := range st.sols {
		m[id] = x.Estado
	}
	return m
}

// only a sent request with the same kind and a TMDB id identified in the library becomes disponible.
func TestAceptacionMarcarDisponibles(t *testing.T) {
	st, s := dispMontar()
	n, err := s.MarcarDisponibles(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("MarcarDisponibles = (%d, %v), want (1, nil)", n, err)
	}
	want := map[int64]string{1: "disponible", 2: "enviada", 3: "enviada", 4: "pendiente"}
	for id, e := range want {
		if st.sols[id].Estado != e {
			t.Errorf("solicitud %d: status = %q, want %q", id, st.sols[id].Estado, e)
		}
	}
}

// A second call is idempotent, and the case without sent requests.
func TestAceptacionMarcarDisponiblesIdempotente(t *testing.T) {
	st, s := dispMontar()
	if _, err := s.MarcarDisponibles(context.Background()); err != nil {
		t.Fatal(err)
	}
	antes := dispEstados(st)
	n, err := s.MarcarDisponibles(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("second call = (%d, %v), want (0, nil)", n, err)
	}
	for id, e := range dispEstados(st) {
		if antes[id] != e {
			t.Errorf("request %d changed: %q -> %q", id, antes[id], e)
		}
	}

	vacio := &dispAlmacen{sols: map[int64]store.Solicitud{}, titulos: map[string]bool{}}
	n, err = solicitud.Nuevo(vacio, dispCatalogo{}, nil, nil).MarcarDisponibles(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("without sent = (%d, %v), want (0, nil)", n, err)
	}
}

// failures reading requests, reading the library and updating return an error.
func TestAceptacionMarcarDisponiblesErrores(t *testing.T) {
	fallo := errors.New("simulated failure")
	casos := []struct {
		nombre string
		ajusta func(*dispAlmacen)
	}{
		{"reading requests", func(a *dispAlmacen) { a.errList = fallo }},
		{"reading library", func(a *dispAlmacen) { a.errBib = fallo }},
		{"status update", func(a *dispAlmacen) { a.errCamb = fallo }},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			st, s := dispMontar()
			c.ajusta(st)
			if _, err := s.MarcarDisponibles(context.Background()); err == nil {
				t.Fatal("wanted an error and got nil")
			}
		})
	}
}
