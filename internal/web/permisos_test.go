package web

import (
	"testing"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/ui"
)

func TestVisitanteDeCuenta(t *testing.T) {
	casos := []struct {
		nombre string
		cuenta store.Cuenta
		want   ui.Visitante
	}{
		{"admin", store.Cuenta{Usuario: "admin", Rol: "admin"}, ui.Visitante{Usuario: "admin", Administrar: true, Solicitar: true, Cuentas: true}},
		{"casilla administrar", store.Cuenta{Usuario: "u", Rol: "usuario", Administrar: true}, ui.Visitante{Usuario: "u", Administrar: true}},
		{"casilla solicitar", store.Cuenta{Usuario: "u", Rol: "usuario", Solicitar: true}, ui.Visitante{Usuario: "u", Solicitar: true}},
		{"sin casillas", store.Cuenta{Usuario: "u", Rol: "usuario"}, ui.Visitante{Usuario: "u"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := visitanteDeCuenta(c.cuenta); got != c.want {
				t.Errorf("got %+v, quería %+v", got, c.want)
			}
		})
	}
}
