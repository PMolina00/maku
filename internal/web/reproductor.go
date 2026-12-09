package web

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// registrarReproductor adds GET /play/{id}.
func registrarReproductor(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /play/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		v, err := vistaRepro(r.Context(), st, id)
		if errors.Is(err, sql.ErrNoRows) {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "browse.err.no_file_page")))
			return
		}
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		if perfil, hay := perfilDe(r); hay {
			if pos, visto, ok, err := st.ProgresoDe(perfil, id); err == nil && ok && !visto && pos > 10 {
				v.Pos = pos
			}
		}
		if sig, ok, err := st.SiguienteArchivo(id); err == nil && ok {
			v.Siguiente = "/play/" + strconv.FormatInt(sig, 10)
		}
		pintar(w, r, http.StatusOK, ui.Reproductor(assets.URLCSS, assets.URLHls, assets.URLPlayer, assets.URLControles, assets.URLSubs, v))
	})
}

// vistaRepro resolves the title (and season/episode) of a file.
func vistaRepro(ctx context.Context, st *store.Store, id int64) (ui.ReproVista, error) {
	f, err := st.ObtenerFile(id)
	if err != nil {
		return ui.ReproVista{}, err
	}
	v := ui.ReproVista{FileID: id, TitleID: f.TitleID}
	if f.EpisodeID != 0 {
		ep, err := st.ObtenerEpisode(f.EpisodeID)
		if err != nil {
			return v, err
		}
		se, err := st.ObtenerSeason(ep.SeasonID)
		if err != nil {
			return v, err
		}
		v.TitleID = se.TitleID
		v.Episodio = i18n.T(ctx, "browse.player.episode", se.Number, ep.Number)
	}
	t, err := st.ObtenerTitle(v.TitleID)
	v.Titulo = t.Name
	return v, err
}
