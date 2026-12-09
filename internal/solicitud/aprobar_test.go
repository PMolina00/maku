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

var (
	_ solicitud.Agregador = (*arr.Radarr)(nil)
	_ solicitud.Agregador = (*arr.Sonarr)(nil)
	_ solicitud.Catalogo  = (*meta.Cliente)(nil)
	_ solicitud.Almacen   = (*store.Store)(nil)
)

// almacenSol keeps a request and records the last status change.
type almacenSol struct {
	solicitud.Almacen
	x           store.Solicitud
	existe      bool
	errPorID    error
	estado, mot string
	cambios     int
}

func (a *almacenSol) SolicitudPorID(int64) (store.Solicitud, bool, error) {
	return a.x, a.existe, a.errPorID
}
func (a *almacenSol) CambiarEstadoSolicitud(_ int64, estado, motivo string) error {
	a.estado, a.mot = estado, motivo
	a.cambios++
	return nil
}

type catalogoIDs struct {
	solicitud.Catalogo
	err error
}

func (c catalogoIDs) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, c.err
}

// Internal errors of Rechazar: no request, store failure and non-pending status.
func TestRechazarErrores(t *testing.T) {
	fallo := errors.New("down")
	casos := []struct {
		nombre string
		st     *almacenSol
		quiere error
	}{
		{"does not exist", &almacenSol{}, solicitud.ErrNoExiste},
		{"store error", &almacenSol{errPorID: fallo}, fallo},
		{"invalid status", &almacenSol{existe: true, x: store.Solicitud{Estado: "fallida"}}, solicitud.ErrEstadoInvalido},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := solicitud.Nuevo(c.st, nil, nil, nil)
			err := s.Rechazar(context.Background(), 1, "motivo")
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, want %v", err, c.quiere)
			}
			if c.st.cambios != 0 {
				t.Fatalf("must not change the status")
			}
		})
	}
}

// Internal errors of Aprobar: no request, invalid status, store failure,
// catalog failure and unconfigured target.
func TestAprobarErrores(t *testing.T) {
	fallo := errors.New("down")
	casos := []struct {
		nombre     string
		st         *almacenSol
		kind       string
		quiere     error
		wantEstado string
	}{
		{"does not exist", &almacenSol{}, "movie", solicitud.ErrNoExiste, ""},
		{"invalid status", &almacenSol{existe: true, x: store.Solicitud{Estado: "enviada"}}, "movie", solicitud.ErrEstadoInvalido, ""},
		{"store error", &almacenSol{errPorID: fallo}, "movie", fallo, ""},
		{"IDsExternos error", &almacenSol{existe: true, x: store.Solicitud{Estado: "pendiente", Kind: "show"}}, "show", fallo, "fallida"},
		{"no target", &almacenSol{existe: true, x: store.Solicitud{Estado: "pendiente", Kind: "movie"}}, "movie", solicitud.ErrSinDestino, "fallida"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := solicitud.Nuevo(c.st, catalogoIDs{err: fallo}, nil, &acpAgregador{})
			err := s.Aprobar(context.Background(), 1)
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, want %v", err, c.quiere)
			}
			if c.st.estado != c.wantEstado {
				t.Fatalf("status = %q, want %q", c.st.estado, c.wantEstado)
			}
			if c.wantEstado == "" && c.st.cambios != 0 {
				t.Fatalf("must not change the status")
			}
		})
	}
}
