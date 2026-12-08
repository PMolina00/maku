package web

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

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

// msgTMDBCaido es el aviso al usuario cuando TMDB no responde (red, clave o estado inesperado).
const msgTMDBCaido = "TMDB no responde ahora mismo; probá de nuevo en unos minutos."

// solicitarPOST registra la solicitud y redirige a /solicitudes; los errores esperados de Pedir vuelven a la búsqueda con 409.
func solicitarPOST(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		if d.Solicitudes == nil {
			pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, "Las solicitudes no están disponibles ahora mismo"))
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
		if err := r.ParseForm(); err != nil {
			http.Error(w, "formulario inválido", http.StatusBadRequest)
			return
		}
		kind := r.PostForm.Get("kind")
		id, err := strconv.ParseInt(r.PostForm.Get("tmdb_id"), 10, 64)
		if (kind != "movie" && kind != "show") || err != nil || id <= 0 {
			http.Error(w, "solicitud inválida", http.StatusBadRequest)
			return
		}
		cuenta, _ := cuentaDe(r)
		if kind == "show" {
			vals := r.PostForm["temporada"]
			if len(vals) > 100 {
				http.Error(w, "demasiadas temporadas", http.StatusBadRequest)
				return
			}
			temporadas := make([]int, 0, len(vals))
			for _, v := range vals {
				n, err := strconv.Atoi(v)
				if err != nil || n < 0 {
					http.Error(w, "temporada inválida", http.StatusBadRequest)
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
			pintar(w, r, http.StatusBadRequest, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: "Elegí al menos una temporada."}))
			return
		case errors.Is(err, solicitud.ErrTemporadaInexistente):
			pintar(w, r, http.StatusBadRequest, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: "Esa serie no tiene alguna de las temporadas elegidas."}))
			return
		case errors.Is(err, meta.ErrNoEncontrado):
			pintar(w, r, http.StatusNotFound, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: "No encontramos ese título."}))
			return
		case errors.Is(err, solicitud.ErrCatalogo):
			slog.Warn("solicitar: TMDB no disponible", "error", err)
			pintar(w, r, http.StatusBadGateway, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: msgTMDBCaido}))
			return
		case errors.Is(err, solicitud.ErrYaDisponible):
			msg = "Ese título ya está en la biblioteca."
		case errors.Is(err, solicitud.ErrYaSolicitada):
			msg = "Ese título ya tiene una solicitud activa."
		case errors.Is(err, solicitud.ErrSinDestino):
			msg = "No hay Radarr/Sonarr configurado para este tipo de título."
		default:
			errorPagina(w, r, err)
			return
		}
		pintar(w, r, http.StatusConflict, ui.SolicitarPagina(assets.URLCSS, ui.SolicitarVista{Mensaje: msg}))
	}
}

// solicitarGET muestra el buscador de TMDB y, con q, cada resultado con su situación.
func solicitarGET(d Deps) http.HandlerFunc {
	dest := nuevosDestacados(d) // una caché por router: registrarRutas llama a esto una vez por router
	return func(w http.ResponseWriter, r *http.Request) {
		if d.Solicitudes == nil {
			pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, "Las solicitudes no están disponibles."))
			return
		}
		v := ui.SolicitarVista{Q: recortar(r.URL.Query().Get("q"), consultaMax)}
		parcial := r.URL.Query().Get("parcial") == "1"
		if v.Q == "" {
			v.Filas = dest.filas(r.Context())
		} else {
			if d.TMDB == nil {
				v.Mensaje = "La búsqueda no está disponible: falta configurar la clave de TMDB (tmdb.api_key)."
				pintar(w, r, http.StatusServiceUnavailable, ui.SolicitarPagina(assets.URLCSS, v))
				return
			}
			rs, err := d.TMDB.BuscarTodo(r.Context(), v.Q)
			if err != nil {
				// La búsqueda en vivo (parcial) navega a la página completa ante un fallo: ahí se ve el aviso.
				slog.Warn("solicitar: TMDB no disponible", "error", err)
				v.Mensaje = msgTMDBCaido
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

// situacionSolicitar devuelve el resultado con su situación: en la biblioteca, solicitada, sin destino o solicitable.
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
