package web

import (
	"net"
	"net/http"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarCuenta) }

// registrarCuenta adds GET /cuenta (account data and password form).
func registrarCuenta(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /cuenta", func(w http.ResponseWriter, r *http.Request) {
		c, ok := cuentaDe(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		pintar(w, r, http.StatusOK, ui.Cuenta(assets.URLCSS, vistaCuenta(c, "")))
	})
	mux.HandleFunc("POST /cuenta/clave", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "admin.http.origin"), http.StatusForbidden)
			return
		}
		c, ok := cuentaDe(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.form"), http.StatusBadRequest)
			return
		}
		rechazar := func(estado int, mensaje string) {
			pintar(w, r, estado, ui.Cuenta(assets.URLCSS, vistaCuenta(c, mensaje)))
		}
		// Length and repetition are validated before the limit: they do not count as an attempt.
		nueva := r.PostForm.Get("nueva")
		switch auth.ValidarClave(nueva) {
		case auth.ErrClaveCorta:
			rechazar(http.StatusBadRequest, i18n.T(r.Context(), "admin.err.new_password_short"))
			return
		case auth.ErrClaveLarga:
			rechazar(http.StatusBadRequest, i18n.T(r.Context(), "admin.err.new_password_long"))
			return
		}
		if nueva != r.PostForm.Get("repetir") {
			rechazar(http.StatusBadRequest, i18n.T(r.Context(), "admin.err.new_password_mismatch"))
			return
		}
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if !d.Auth.PermitirIntento(ip) {
			rechazar(http.StatusTooManyRequests, i18n.T(r.Context(), "admin.err.too_many_attempts"))
			return
		}
		completa, ok := d.Auth.VerificarCuenta(c.Usuario, r.PostForm.Get("actual"))
		if !ok {
			rechazar(http.StatusBadRequest, i18n.T(r.Context(), "admin.err.current_password"))
			return
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(nueva), bcrypt.DefaultCost)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		perfil, tienePerfil := perfilDe(r)
		completa.Hash = string(hash)
		if err := d.Store.ActualizarCuenta(completa); err != nil {
			errorPagina(w, r, err)
			return
		}
		if err := d.Auth.CerrarSesionesDe(c.ID); err != nil {
			errorPagina(w, r, err)
			return
		}
		token, err := d.Auth.NuevaSesionDe(c.ID)
		if err == nil && tienePerfil && perfil != 0 {
			err = d.Auth.FijarPerfil(token, perfil)
		}
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		ponerCookie(w, r, token, time.Now().Add(auth.DuracionSesion), int(auth.DuracionSesion/time.Second))
		http.Redirect(w, r, "/cuenta", http.StatusSeeOther)
	})
}

func vistaCuenta(c store.Cuenta, mensaje string) ui.CuentaVista {
	return ui.CuentaVista{
		Usuario: c.Usuario, Rol: c.Rol, Mensaje: mensaje,
		Administrar: c.Administrar, Solicitar: c.Solicitar, AutoAprobar: c.AutoAprobar,
	}
}
