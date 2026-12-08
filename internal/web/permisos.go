package web

import (
	"net/http"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// visitanteDeCuenta construye el Visitante de una cuenta (Perfil y Color vacíos).
func visitanteDeCuenta(c store.Cuenta) ui.Visitante {
	admin := c.Rol == "admin"
	return ui.Visitante{
		Usuario:     c.Usuario,
		Administrar: admin || c.Administrar,
		Solicitar:   admin || c.Solicitar,
		Cuentas:     admin,
	}
}

// exigirPermiso ejecuta h solo si la cuenta tiene el permiso ("administrar",
// "solicitar" o "cuentas"); si no, responde 403 con la página de error.
func exigirPermiso(permiso string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, _ := cuentaDe(r)
		v := visitanteDeCuenta(c)
		ok := false
		switch permiso {
		case "administrar":
			ok = v.Administrar
		case "solicitar":
			ok = v.Solicitar
		case "cuentas":
			ok = v.Cuentas
		}
		if !ok {
			pintar(w, r, http.StatusForbidden, ui.Error(assets.URLCSS, http.StatusForbidden, "No tenés permiso para entrar acá."))
			return
		}
		h(w, r)
	}
}
