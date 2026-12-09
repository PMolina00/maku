package solicitud

import (
	"errors"
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

// corAlmacen is an AlmacenTemporadas that fails when reading requests or the library.
type corAlmacen struct {
	Almacen
	errSol, errBib error
}

func (d corAlmacen) SolicitudesActivas(string, int64) ([]store.Solicitud, error) {
	return nil, d.errSol
}

func (d corAlmacen) TemporadasEnBiblioteca(int64) ([]int, error) { return nil, d.errBib }

func TestCoberturaPropagaErrores(t *testing.T) {
	boom := errors.New("boom")
	casos := map[string]corAlmacen{
		"solicitudes": {errSol: boom},
		"biblioteca":  {errBib: boom},
	}
	for nombre, alm := range casos {
		t.Run(nombre, func(t *testing.T) {
			_, err := Nuevo(alm, nil, nil, nil).Cobertura(1)
			if !errors.Is(err, boom) {
				t.Fatalf("error = %v", err)
			}
		})
	}
}
