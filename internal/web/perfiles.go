package web

import (
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarPerfiles) }

// registrarPerfiles añade GET /perfiles (lista los perfiles de la cuenta) y
// POST /perfiles/elegir (fija el perfil activo de la sesión y vuelve al inicio).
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
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		c, err := r.Cookie(cookieSesion)
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "formulario inválido", http.StatusBadRequest)
			return
		}
		id, err := strconv.ParseInt(r.PostForm.Get("perfil"), 10, 64)
		if err != nil {
			http.Error(w, "perfil inválido", http.StatusBadRequest)
			return
		}
		if err := d.Auth.FijarPerfil(c.Value, id); err != nil {
			http.Error(w, "ese perfil no es de tu cuenta", http.StatusForbidden)
			return
		}
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
}
