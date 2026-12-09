package web

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
)

// destinoSeguro accepts only local paths ("/something", never "//host" or with a backslash).
func destinoSeguro(s, defecto string) string {
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\\r\n") {
		return defecto
	}
	return s
}

// registrarLista adds POST /title/{id}/lista: toggles (or adds/removes with accion) and redirects (session required).
func registrarLista(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("POST /title/{id}/lista", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "browse.http.origin"), http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_form"), http.StatusBadRequest)
			return
		}
		id, err := idTitulo(r.PathValue("id"))
		if err != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_id"), http.StatusBadRequest)
			return
		}
		if _, err := st.ObtenerTitle(id); err != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.no_title"), http.StatusNotFound)
			return
		}
		perfil, activo := perfilDe(r)
		switch {
		case !activo: // without an active profile no list is modified
		case r.PostForm.Get("accion") == "agregar":
			err = st.FijarLista(perfil, id, true)
		case r.PostForm.Get("accion") == "quitar":
			err = st.FijarLista(perfil, id, false)
		default:
			_, err = st.AlternarLista(perfil, id)
		}
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		http.Redirect(w, r, destinoSeguro(r.PostForm.Get("volver"), rutaTitulo(id)), http.StatusSeeOther)
	})
}

func idTitulo(s string) (int64, error) {
	id, err := strconv.ParseInt(s, 10, 64)
	if err == nil && id <= 0 {
		err = strconv.ErrRange
	}
	return id, err
}
