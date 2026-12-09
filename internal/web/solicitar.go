package web

import (
	"errors"
	"fmt"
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
		mux.HandleFunc("GET /solicitar", exigirPermiso("solicitar", solicitarGET(d)))
		mux.HandleFunc("POST /solicitar", exigirPermiso("solicitar", solicitarPOST(d)))
	})
}

// solicitarPOST records the request and redirects to /solicitudes; expected Pedir errors go back to the search with 409.
func solicitarPOST(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "requests.err.origin"), http.StatusForbidden)
			return
		}
		if d.Solicitudes == nil {
			pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, i18n.T(r.Context(), "requests.err.unavailable_now")))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, i18n.T(r.Context(), "requests.err.invalid_form"), http.StatusBadRequest)
			return
		}
		kind := r.PostForm.Get("kind")
		id, err := strconv.ParseInt(r.PostForm.Get("tmdb_id"), 10, 64)
		if (kind != "movie" && kind != "show") || err != nil || id <= 0 {
			http.Error(w, i18n.T(r.Context(), "requests.err.invalid_request"), http.StatusBadRequest)
			return
		}
		cuenta, _ := cuentaDe(r)
		if kind == "show" {
			vals := r.PostForm["temporada"]
			if len(vals) > 100 {
				http.Error(w, i18n.T(r.Context(), "requests.err.too_many_seasons"), http.StatusBadRequest)
				return
			}
			temporadas := make([]int, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					http.Error(w, i18n.T(r.Context(), "requests.err.invalid_season"), http.StatusBadRequest)
					return
				}
				temporadas = append(temporadas, n)
			}
			_, err = d.Solicitudes.PedirTemporadas(r.Context(), cuenta, id, temporadas)
		} else {
			_, err = d.Solicitudes.Pedir(r.Context(), cuenta, kind, id)
		}
		var msg string
		switch {
		case err == nil:
			http.Redirect(w, r, "/solicitudes", http.StatusSeeOther)
			return
		case errors.Is(err, solicitud.ErrSinTemporadas):
			pintar(w, r, http.StatusBadRequest, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: i18n.T(r.Context(), "requests.err.no_seasons")}))
			return
		case errors.Is(err, solicitud.ErrTemporadaInexistente):
			pintar(w, r, http.StatusBadRequest, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: i18n.T(r.Context(), "requests.err.season_missing")}))
			return
		case errors.Is(err, meta.ErrNoEncontrado):
			pintar(w, r, http.StatusNotFound, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: i18n.T(r.Context(), "requests.err.title_not_found")}))
			return
		case errors.Is(err, solicitud.ErrCatalogo):
			slog.Warn("solicitar: TMDB unavailable", "error", err)
			pintar(w, r, http.StatusBadGateway, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: i18n.T(r.Context(), "requests.err.tmdb_down")}))
			return
		case errors.Is(err, solicitud.ErrYaDisponible):
			msg = i18n.T(r.Context(), "requests.err.already_available")
		case errors.Is(err, solicitud.ErrYaSolicitada):
			msg = i18n.T(r.Context(), "requests.err.already_requested")
		case errors.Is(err, solicitud.ErrSinDestino):
			msg = i18n.T(r.Context(), "requests.err.no_target")
		default:
			errorPagina(w, r, err)
			return
		}
		pintar(w, r, http.StatusConflict, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: msg}))
	}
}

// solicitarGET shows the TMDB search and, with q, each result with its status.
func solicitarGET(d Deps) http.HandlerFunc {
	dest := nuevosDestacados(d) // one cache per router: registrarRutas calls this once per router
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Solicitudes == nil {
			if r.URL.Query().Get("parcial") == "1" {
				// The live search treats an error as "navigate to the full page", which explains it.
				pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, i18n.T(r.Context(), "requests.err.unavailable")))
				return
			}
			// Not a failure: requests are simply not enabled on this server.
			pintar(w, r, http.StatusOK, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: i18n.T(r.Context(), "requests.err.not_enabled")}))
			return
		}
		v := ui.SolicitarVista{Q: recortar(r.URL.Query().Get("q"), consultaMax)}
		parcial := r.URL.Query().Get("parcial") == "1"
		if v.Q == "" {
			v.Filas = dest.filas(r.Context())
		} else {
			if d.TMDB == nil {
				v.Mensaje = i18n.T(r.Context(), "requests.err.search_off")
				pintar(w, r, http.StatusServiceUnavailable, ui.SolicitarPagina(assets.URLCSS, v))
				return
			}
			rs, err := d.TMDB.BuscarTodo(r.Context(), v.Q)
			if err != nil {
				// Live search (parcial) navigates to the full page on failure: the notice is visible there.
				slog.Warn("solicitar: TMDB unavailable", "error", err)
				v.Mensaje = i18n.T(r.Context(), "requests.err.tmdb_down")
				pintar(w, r, http.StatusBadGateway, ui.SolicitarPagina(assets.URLCSS, v))
				return
			}
			for _, x := range rs {
				s, err := situacionSolicitar(d, x.Kind, x.ID)
				if err != nil {
					errorPagina(w, r, err)
					return
				}
				s.Titulo, s.Anio, s.Sinopsis, s.Poster = x.Titulo, x.Anio, x.Sinopsis, x.Poster
				v.Resultados = append(v.Resultados, s)
			}
		}
		if parcial {
			w.Header().Set("Cache-Control", "no-store")
			pintar(w, r, http.StatusOK, ui.SolicitarResultados(v))
			return
		}
		pintar(w, r, http.StatusOK, ui.SolicitarPagina(assets.URLCSS, v))
	}
}

// situacionSolicitar returns the result with its status: in the library, requested, no destination or requestable.
func situacionSolicitar(d Deps, kind string, id int64) (ui.ResultadoSolicitar, error) {
	res := ui.ResultadoSolicitar{TMDBID: id, Kind: kind}
	ficha, esta, err := d.Store.TituloPorTMDB(kind, id)
	if err != nil {
		return res, err
	}
	if esta {
		res.Situacion, res.Ficha = ui.YaEsta, fmt.Sprintf("/title/%d", ficha)
		return res, nil
	}
	sol, activa, err := d.Store.SolicitudActiva(kind, id)
	if err != nil {
		return res, err
	}
	switch {
	case activa:
		res.Situacion, res.Estado = ui.YaSolicitada, sol.Estado
	case !d.Solicitudes.Disponibilidad(kind):
		res.Situacion = ui.NoDisponible
	}
	return res, nil
}
