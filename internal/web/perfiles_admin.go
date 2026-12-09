package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() { registrarRutas(registrarPerfilesAdmin) }

// registrarPerfilesAdmin adds GET /perfiles/administrar with the profiles of the session's account.
func registrarPerfilesAdmin(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /perfiles/administrar", func(w http.ResponseWriter, r *http.Request) {
		cuenta, ok := cuentaDe(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		pintarPerfilesAdmin(w, r, d, cuenta.ID, http.StatusOK, "")
	})
	mux.HandleFunc("POST /perfiles/crear", perfilPOST(d, false, func(cuentaID, _ int64, nombre, color string) error {
		_, err := d.Store.CrearPerfil(cuentaID, nombre, color)
		return err
	}))
	mux.HandleFunc("POST /perfiles/{id}/editar", perfilPOST(d, true, func(_, id int64, nombre, color string) error {
		return d.Store.EditarPerfil(id, nombre, color)
	}))
	mux.HandleFunc("POST /perfiles/{id}/borrar", perfilPOST(d, true, func(_, id int64, _, _ string) error {
		return d.Store.BorrarPerfil(id)
	}))
}

// perfilPOST validates origin and body and, if conPerfil, that the route's profile belongs to the account.
// It applies the action and returns to the management page.
func perfilPOST(d Deps, conPerfil bool, accion func(cuentaID, id int64, nombre, color string) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		cuenta, ok := cuentaDe(r)
		if !ok {
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form", http.StatusBadRequest)
			return
		}
		var id int64
		if conPerfil {
			var err error
			id, err = strconv.ParseInt(r.PathValue("id"), 10, 64)
			if err != nil {
				http.Error(w, "profile not allowed", http.StatusForbidden)
				return
			}
			p, existe, err := d.Store.PerfilDe(id)
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			if !existe || p.CuentaID != cuenta.ID {
				http.Error(w, "profile not allowed", http.StatusForbidden)
				return
			}
		}
		nombre := r.PostForm.Get("nombre")
		borrar := strings.HasSuffix(r.URL.Path, "/borrar")
		if err := accion(cuenta.ID, id, nombre, r.PostForm.Get("color")); err != nil {
			var msg string
			switch {
			case errors.Is(err, store.ErrDemasiadosPerfiles):
				msg = "You already have the maximum of 6 profiles. Delete one before adding another."
			case errors.Is(err, store.ErrUltimoPerfil):
				msg = "You cannot delete your only profile."
			case !borrar && strings.TrimSpace(nombre) == "":
				msg = "Enter a name for the profile."
			case !borrar && strings.Contains(err.Error(), "already exists"):
				msg = "You already have a profile with that name. Choose another."
			default:
				errorPagina(w, r, err)
				return
			}
			pintarPerfilesAdmin(w, r, d, cuenta.ID, http.StatusBadRequest, msg)
			return
		}
		http.Redirect(w, r, "/perfiles/administrar", http.StatusSeeOther)
	}
}

// pintarPerfilesAdmin renders the management page with the current profiles and, if any, a message.
func pintarPerfilesAdmin(w http.ResponseWriter, r *http.Request, d Deps, cuentaID int64, estado int, mensaje string) {
	perfiles, err := d.Store.PerfilesDe(cuentaID)
	if err != nil {
		errorPagina(w, r, err)
		return
	}
	v := ui.PerfilesAdminVista{Mensaje: mensaje}
	for _, p := range perfiles {
		v.Perfiles = append(v.Perfiles, ui.PerfilAdminFila{ID: p.ID, Nombre: p.Nombre, Color: p.Color})
	}
	pintar(w, r, estado, ui.PerfilesAdmin(assets.URLCSS, v))
}
