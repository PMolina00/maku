package web

import (
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarPerfiles) }

// registrarPerfiles adds GET /perfiles (lists the account's profiles) and
// POST /perfiles/elegir (sets the session's active profile and returns home).
func registrarPerfiles(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /perfiles", func(w http.ResponseWriter, r *http.Request) {
		cuenta, ok := cuentaDe(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		perfiles, err := d.Store.PerfilesDe(cuenta.ID)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		var v ui.PerfilesVista
		for _, p := range perfiles {
			v.Perfiles = append(v.Perfiles, ui.PerfilTarjeta{ID: p.ID, Nombre: p.Nombre, Color: p.Color})
		}
		pintar(w, r, http.StatusOK, ui.Perfiles(assets.URLCSS, v))
	})
	mux.HandleFunc("POST /perfiles/elegir", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "admin.http.origin"), http.StatusForbidden)
			return
		}
		c, err := r.Cookie(cookieSesion)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.form"), http.StatusBadRequest)
			return
		}
		id, err := strconv.ParseInt(r.PostForm.Get("perfil"), 10, 64)
		if err != nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.profile_invalid"), http.StatusBadRequest)
			return
		}
		if err := d.Auth.FijarPerfil(c.Value, id); err != nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.profile_foreign"), http.StatusForbidden)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
}
