package web

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// registrarIdentificar adds GET and POST /title/{id}/identificar (session required).
func registrarIdentificar(mux *http.ServeMux, d Deps) {
	st := d.Store
	// titulo validates the route id and loads the title; on failure it has already responded.
	titulo := func(w http.ResponseWriter, r *http.Request) (store.Title, bool) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, i18n.T(r.Context(), "browse.err.invalid_title_id")))
			return store.Title{}, false
		}
		t, err := st.ObtenerTitle(id)
		if errors.Is(err, sql.ErrNoRows) {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "browse.err.no_title_page")))
			return t, false
		}
		if err != nil {
			errorPagina(w, r, err)
			return t, false
		}
		return t, true
	}
	mux.HandleFunc("GET /title/{id}/identificar", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		t, ok := titulo(w, r)
		if !ok {
			return
		}
		v := ui.IdentificarVista{Title: t, Nombre: t.Name, TMDBActivo: d.TMDB != nil, Q: t.Name}
		if t.Year > 0 {
			v.Anio = strconv.Itoa(t.Year)
		}
		if m, err := st.LeerMeta(t.ID); err == nil && m.Estado == store.MetaIdentificado && m.Titulo != "" {
			v.Nombre = m.Titulo
		}
		if q := strings.TrimSpace(r.URL.Query().Get("q")); q != "" && d.TMDB != nil {
			anio, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("anio")))
			v.Q, v.Anio, v.Buscado = q, "", true
			if anio > 0 {
				v.Anio = strconv.Itoa(anio)
			}
			cs, err := d.TMDB.Candidatos(r.Context(), t.Kind, q, anio)
			switch {
			case errors.Is(err, meta.ErrNoEncontrado):
				v.Aviso = i18n.T(r.Context(), "browse.identify.none_found")
			case err != nil:
				v.Aviso = i18n.T(r.Context(), "browse.identify.query_failed")
			default:
				for _, c := range cs {
					v.Candidatos = append(v.Candidatos, ui.CandidatoVista{ID: c.ID, Titulo: c.Titulo, Original: c.Original, Anio: c.Anio, Sinopsis: c.Sinopsis})
				}
			}
		}
		pintar(w, r, http.StatusOK, ui.Identificar(assets.URLCSS, v))
	}))
	mux.HandleFunc("POST /title/{id}/identificar", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "browse.http.origin"), http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_form"), http.StatusBadRequest)
			return
		}
		t, ok := titulo(w, r)
		if !ok {
			return
		}
		if r.PostForm.Get("quitar") == "1" {
			if err := meta.Quitar(st, d.DirImg, t); err != nil {
				errorPagina(w, r, err)
				return
			}
			http.Redirect(w, r, rutaTitulo(t.ID), http.StatusSeeOther)
			return
		}
		tmdbID, err := strconv.ParseInt(strings.TrimSpace(r.PostForm.Get("tmdb_id")), 10, 64)
		if err != nil || tmdbID <= 0 {
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, i18n.T(r.Context(), "browse.err.tmdb_id_number")))
			return
		}
		if d.TMDB == nil {
			pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, i18n.T(r.Context(), "browse.err.tmdb_disabled")))
			return
		}
		switch err := d.TMDB.Aplicar(r.Context(), st, d.DirImg, t, tmdbID, d.Logger); {
		case errors.Is(err, meta.ErrNoEncontrado):
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, i18n.T(r.Context(), "browse.err.tmdb_no_id")))
		case err != nil:
			d.Logger.Warn("manual identification", "titulo", t.Name, "error", err)
			pintar(w, r, http.StatusBadGateway, ui.Error(assets.URLCSS, http.StatusBadGateway, i18n.T(r.Context(), "browse.err.tmdb_query")))
		default:
			http.Redirect(w, r, rutaTitulo(t.ID), http.StatusSeeOther)
		}
	}))
}

func rutaTitulo(id int64) string { return "/title/" + strconv.FormatInt(id, 10) }
