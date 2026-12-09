package web

import (
	"net/http"
	"strconv"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarUsuariosClave) }

// registrarUsuariosClave adds POST /admin/usuarios/{id}/clave ("cuentas" permission).
func registrarUsuariosClave(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("POST /admin/usuarios/{id}/clave", exigirPermiso("cuentas", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			pintar(w, r, http.StatusForbidden, ui.Error(assets.URLCSS, http.StatusForbidden, i18n.T(r.Context(), "admin.err.origin_page")))
			return
		}
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "admin.err.no_account")))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.form"), http.StatusBadRequest)
			return
		}
		c, ok, err := d.Store.CuentaPorID(id)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		if !ok {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "admin.err.no_account")))
			return
		}
		clave := r.PostForm.Get("clave")
		msg := ""
		switch auth.ValidarClave(clave) {
		case auth.ErrClaveCorta:
			msg = i18n.T(r.Context(), "admin.err.password_short")
		case auth.ErrClaveLarga:
			msg = i18n.T(r.Context(), "admin.err.password_long")
		}
		if msg != "" {
			pintar(w, r, http.StatusBadRequest, ui.UsuarioEditar(assets.URLCSS, ui.UsuarioEditarVista{
				ID: c.ID, Usuario: c.Usuario, Rol: c.Rol, Administrar: c.Administrar, Solicitar: c.Solicitar,
				AutoAprobar: c.AutoAprobar, Activa: c.Activa, Error: msg,
			}))
			return
		}
		h, err := bcrypt.GenerateFromPassword([]byte(clave), bcrypt.DefaultCost)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		c.Hash = string(h)
		if err := d.Store.ActualizarCuenta(c); err != nil {
			errorPagina(w, r, err)
			return
		}
		if err := d.Auth.CerrarSesionesDe(c.ID); err != nil {
			errorPagina(w, r, err)
			return
		}
		http.Redirect(w, r, "/admin/usuarios/"+strconv.FormatInt(c.ID, 10), http.StatusSeeOther)
	}))
}
