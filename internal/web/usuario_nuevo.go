package web

import (
	"net/http"

	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarUsuarioNuevo) }

// registrarUsuarioNuevo adds GET /admin/usuarios/nuevo ("cuentas" permission).
func registrarUsuarioNuevo(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin/usuarios/nuevo", exigirPermiso("cuentas", func(w http.ResponseWriter, r *http.Request) {
		pintar(w, r, http.StatusOK, ui.AdminUsuarioNuevo(assets.URLCSS, "", "", ""))
	}))
}
