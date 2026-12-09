package web

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET /solicitar/{kind}/{tmdbID}", solicitarDetalleGET(d))
	})
}

// solicitarDetalleGET shows the TMDB page of a movie or series with its status in maku.
// The router enforces the session for all routes.
func solicitarDetalleGET(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind := r.PathValue("kind")
		id, err := strconv.ParseInt(r.PathValue("tmdbID"), 10, 64)
		if (kind != "movie" && kind != "show") || err != nil || id <= 0 {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.title_not_found")))
			return
		}
		if d.TMDB == nil || d.Solicitudes == nil {
			// Not a failure: requests are simply not enabled on this server.
			pintar(w, r, http.StatusOK, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: i18n.T(r.Context(), "requests.err.not_enabled")}))
			return
		}
		f, err := d.TMDB.Ficha(r.Context(), kind, id)
		if errors.Is(err, meta.ErrNoEncontrado) {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.title_not_found")))
			return
		}
		if err != nil {
			slog.Warn("solicitar detail: TMDB unavailable", "error", err)
			pintar(w, r, http.StatusBadGateway, ui.Error(assets.URLCSS, http.StatusBadGateway, i18n.T(r.Context(), "requests.err.tmdb_down")))
			return
		}
		s, err := situacionSolicitar(d, kind, id)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		det := ui.NuevoDetalleSolicitar(f, s.Situacion)
		var cob solicitud.Cobertura
		if kind == "show" {
			if cob, err = d.Solicitudes.Cobertura(id); err != nil {
				errorPagina(w, r, err)
				return
			}
		}
		det.Completa = len(f.Temporadas) > 0
		for _, t := range f.Temporadas {
			nombre := i18n.T(r.Context(), "requests.seasons.one", strconv.Itoa(t.Numero))
			if t.Numero == 0 {
				nombre = i18n.T(r.Context(), "requests.seasons.specials")
			}
			estado, cubierta := cob.Temporadas[t.Numero]
			if cob.SerieEntera && !cubierta {
				estado, cubierta = cob.EstadoSerie, true
			}
			etiqueta := ""
			if cubierta {
				etiqueta = i18n.T(r.Context(), "requests.detail.season_requested", ui.EtiquetaEstadoSolicitud(r.Context(), estado))
				if estado == "biblioteca" {
					etiqueta = i18n.T(r.Context(), "requests.detail.season_in_library")
				}
			} else {
				det.Completa = false
			}
			det.Lista = append(det.Lista, ui.TemporadaDetalle{Numero: t.Numero, Episodios: t.Episodios, Nombre: nombre, Etiqueta: etiqueta, Marcada: t.Numero == 1 && !cubierta})
		}
		pintar(w, r, http.StatusOK, ui.SolicitarDetalle(assets.URLCSS, det, s))
	}
}
