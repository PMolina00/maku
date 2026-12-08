package web

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// registrarIdentificar añade GET y POST /title/{id}/identificar (sesión obligatoria).
func registrarIdentificar(mux *http.ServeMux, d Deps) {
	st := d.Store
	// titulo valida el id de la ruta y carga el título; si falla ya respondió.
	titulo := func(w http.ResponseWriter, r *http.Request) (store.Title, bool) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, "Identificador de título inválido."))
			return store.Title{}, false
		}
		t, err := st.ObtenerTitle(id)
		if errors.Is(err, sql.ErrNoRows) {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "No existe ese título."))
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
				v.Aviso = "TMDB no encontró nada con ese nombre. Probá con otro nombre, con el título original o sin el año."
			case err != nil:
				v.Aviso = "No se pudo consultar TMDB. Probá de nuevo en un rato."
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
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "formulario inválido", http.StatusBadRequest)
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
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, "El ID de TMDB debe ser un número."))
			return
		}
		if d.TMDB == nil {
			pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, "TMDB está desactivado."))
			return
		}
		switch err := d.TMDB.Aplicar(r.Context(), st, d.DirImg, t, tmdbID, d.Logger); {
		case errors.Is(err, meta.ErrNoEncontrado):
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, "TMDB no tiene ese ID para este tipo de título."))
		case err != nil:
			d.Logger.Warn("identificación manual", "titulo", t.Name, "error", err)
			pintar(w, r, http.StatusBadGateway, ui.Error(assets.URLCSS, http.StatusBadGateway, "No se pudo consultar TMDB."))
		default:
			http.Redirect(w, r, rutaTitulo(t.ID), http.StatusSeeOther)
		}
	}))
}

func rutaTitulo(id int64) string { return "/title/" + strconv.FormatInt(id, 10) }
