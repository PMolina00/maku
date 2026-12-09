package web

import (
	"net/http"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// visitanteDeCuenta builds an account's Visitante (empty Perfil and Color).
func visitanteDeCuenta(c store.Cuenta) ui.Visitante {
	admin := c.Rol == "admin"
	return ui.Visitante{
		Usuario:     c.Usuario,
		Administrar: admin || c.Administrar,
		Solicitar:   admin || c.Solicitar,
		Cuentas:     admin,
	}
}

// exigirPermiso runs h only if the account has the permission ("administrar",
// "solicitar" or "cuentas"); otherwise it responds 403 with the error page.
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
			pintar(w, r, http.StatusForbidden, ui.Error(assets.URLCSS, http.StatusForbidden, i18n.T(r.Context(), "browse.err.forbidden")))
			return
		}
		h(w, r)
	}
}
