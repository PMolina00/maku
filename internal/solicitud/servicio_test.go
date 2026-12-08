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

// Las implementaciones reales cumplen las interfaces del paquete.
var (
	_ solicitud.Almacen   = (*store.Store)(nil)
	_ solicitud.Catalogo  = (*meta.Cliente)(nil)
	_ solicitud.Agregador = (*arr.Radarr)(nil)
	_ solicitud.Agregador = (*arr.Sonarr)(nil)
)

// almacenFalla falla en la consulta de biblioteca o en la de solicitudes activas.
type almacenFalla struct {
	solicitud.Almacen
	enBiblioteca, enActivas error
}

func (a almacenFalla) TituloPorTMDB(string, int64) (int64, bool, error) {
	return 0, false, a.enBiblioteca
}
func (a almacenFalla) SolicitudActiva(string, int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, a.enActivas
}

type agregadorNulo struct{ solicitud.Agregador }

// Los errores del almacén se propagan sin crear la solicitud (CrearSolicitud nulo haría panic).
func TestPedirPropagaErroresDelAlmacen(t *testing.T) {
	fallo := errors.New("bd caída")
	casos := map[string]almacenFalla{
		"biblioteca": {enBiblioteca: fallo},
		"activas":    {enActivas: fallo},
	}
	for nombre, st := range casos {
		t.Run(nombre, func(t *testing.T) {
			s := solicitud.Nuevo(st, nil, agregadorNulo{}, nil)
			_, err := s.Pedir(context.Background(), store.Cuenta{Rol: "admin"}, "movie", 1)
			if !errors.Is(err, fallo) {
				t.Fatalf("error = %v, quería %v", err, fallo)
			}
		})
	}
}
