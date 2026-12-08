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

// almacenSol guarda una solicitud y registra el último cambio de estado.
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

// Errores internos de Rechazar: sin solicitud, fallo del almacén y estado no pendiente.
func TestRechazarErrores(t *testing.T) {
	fallo := errors.New("caído")
	casos := []struct {
		nombre string
		st     *almacenSol
		quiere error
	}{
		{"no existe", &almacenSol{}, solicitud.ErrNoExiste},
		{"error del almacén", &almacenSol{errPorID: fallo}, fallo},
		{"estado inválido", &almacenSol{existe: true, x: store.Solicitud{Estado: "fallida"}}, solicitud.ErrEstadoInvalido},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := solicitud.Nuevo(c.st, nil, nil, nil)
			err := s.Rechazar(context.Background(), 1, "motivo")
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, quería %v", err, c.quiere)
			}
			if c.st.cambios != 0 {
				t.Fatalf("no debía cambiar el estado")
			}
		})
	}
}

// Errores internos de Aprobar: sin solicitud, estado inválido, fallo del almacén,
// del catálogo y destino sin configurar.
func TestAprobarErrores(t *testing.T) {
	fallo := errors.New("caído")
	casos := []struct {
		nombre     string
		st         *almacenSol
		kind       string
		quiere     error
		wantEstado string
	}{
		{"no existe", &almacenSol{}, "movie", solicitud.ErrNoExiste, ""},
		{"estado inválido", &almacenSol{existe: true, x: store.Solicitud{Estado: "enviada"}}, "movie", solicitud.ErrEstadoInvalido, ""},
		{"error del almacén", &almacenSol{errPorID: fallo}, "movie", fallo, ""},
		{"error de IDsExternos", &almacenSol{existe: true, x: store.Solicitud{Estado: "pendiente", Kind: "show"}}, "show", fallo, "fallida"},
		{"sin destino", &almacenSol{existe: true, x: store.Solicitud{Estado: "pendiente", Kind: "movie"}}, "movie", solicitud.ErrSinDestino, "fallida"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := solicitud.Nuevo(c.st, catalogoIDs{err: fallo}, nil, &acpAgregador{})
			err := s.Aprobar(context.Background(), 1)
			if !errors.Is(err, c.quiere) {
				t.Fatalf("error = %v, quería %v", err, c.quiere)
			}
			if c.st.estado != c.wantEstado {
				t.Fatalf("estado = %q, quería %q", c.st.estado, c.wantEstado)
			}
			if c.wantEstado == "" && c.st.cambios != 0 {
				t.Fatalf("no debía cambiar el estado")
			}
		})
	}
}
