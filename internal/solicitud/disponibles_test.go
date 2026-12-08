package solicitud_test

import (
	"context"
	"errors"
	"testing"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// falsoDisp implementa solo lo que usa MarcarDisponibles.
type falsoDisp struct {
	solicitud.Almacen
	errList, errBib, errCamb error
}

func (f *falsoDisp) SolicitudesPorEstado(...string) ([]store.Solicitud, error) {
	return []store.Solicitud{{ID: 1, Kind: "movie", TMDBID: 100, Estado: "enviada"}}, f.errList
}

func (f *falsoDisp) TituloPorTMDB(string, int64) (int64, bool, error) { return 1, true, f.errBib }

func (f *falsoDisp) CambiarEstadoSolicitud(int64, string, string) error { return f.errCamb }

func TestMarcarDisponiblesEnvuelveErrores(t *testing.T) {
	fallo := errors.New("fallo simulado")
	casos := map[string]*falsoDisp{
		"lectura":       {errList: fallo},
		"biblioteca":    {errBib: fallo},
		"actualización": {errCamb: fallo},
	}
	for nombre, f := range casos {
		t.Run(nombre, func(t *testing.T) {
			n, err := solicitud.Nuevo(f, nil, nil, nil).MarcarDisponibles(context.Background())
			if !errors.Is(err, fallo) || n != 0 {
				t.Fatalf("= (%d, %v), quería (0, error que envuelve el fallo)", n, err)
			}
		})
	}
}
