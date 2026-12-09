package web

import (
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarUsuariosBorrar) }

// registrarUsuariosBorrar adds POST /admin/usuarios/{id}/borrar ("cuentas" permission).
func registrarUsuariosBorrar(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("POST /admin/usuarios/{id}/borrar", exigirPermiso("cuentas", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		noExiste := func() {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "No such account."))
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			noExiste()
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		c, ok, err := d.Store.CuentaPorID(id)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		if !ok {
			noExiste()
			return
		}
		msg := ""
		if yo, _ := cuentaDe(r); yo.ID == c.ID {
			msg = "You cannot delete the account you are signed in with."
		} else if r.PostForm.Get("confirmar") != c.Usuario {
			msg = "Type the username to confirm the deletion."
		} else if c.Rol == "admin" && c.Activa {
			n, err := d.Store.ContarAdmins()
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			if n <= 1 {
				msg = "The last active admin account cannot be deleted."
			}
		}
		if msg != "" {
			pintar(w, r, http.StatusBadRequest, ui.UsuarioEditar(assets.URLCSS, ui.UsuarioEditarVista{
				ID: c.ID, Usuario: c.Usuario, Rol: c.Rol, Administrar: c.Administrar, Solicitar: c.Solicitar,
				AutoAprobar: c.AutoAprobar, Activa: c.Activa, Error: msg,
			}))
			return
		}
		if err := d.Store.BorrarCuenta(c.ID); err != nil {
			errorPagina(w, r, err)
			return
		}
		http.Redirect(w, r, "/admin/usuarios", http.StatusSeeOther)
	}))
}
