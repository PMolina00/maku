package web

import (
	"errors"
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
		mux.HandleFunc("GET /solicitar/{kind}/{tmdbID}", solicitarDetalleGET(d))
	})
}

// solicitarDetalleGET muestra la ficha de TMDB de una película o serie con su estado en maku.
// La sesión la exige el router para todas las rutas.
func solicitarDetalleGET(d Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind := r.PathValue("kind")
		id, err := strconv.ParseInt(r.PathValue("tmdbID"), 10, 64)
		if (kind != "movie" && kind != "show") || err != nil || id <= 0 {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "No encontramos ese título."))
			return
		}
		if d.TMDB == nil || d.Solicitudes == nil {
			pintar(w, r, http.StatusServiceUnavailable, ui.Error(assets.URLCSS, http.StatusServiceUnavailable, "Las solicitudes no están disponibles."))
			return
		}
		f, err := d.TMDB.Ficha(r.Context(), kind, id)
		if errors.Is(err, meta.ErrNoEncontrado) {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "No encontramos ese título."))
			return
		}
		if err != nil {
			slog.Warn("detalle de solicitar: TMDB no disponible", "error", err)
			pintar(w, r, http.StatusBadGateway, ui.Error(assets.URLCSS, http.StatusBadGateway, msgTMDBCaido))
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
			nombre := "Temporada " + strconv.Itoa(t.Numero)
			if t.Numero == 0 {
				nombre = "Especiales"
			}
			estado, cubierta := cob.Temporadas[t.Numero]
			if cob.SerieEntera && !cubierta {
				estado, cubierta = cob.EstadoSerie, true
			}
			etiqueta := ""
			if cubierta {
				etiqueta = "Solicitada: " + estado
				if estado == "biblioteca" {
					etiqueta = "En la biblioteca"
				}
			} else {
				det.Completa = false
			}
			det.Lista = append(det.Lista, ui.TemporadaDetalle{Numero: t.Numero, Episodios: t.Episodios, Nombre: nombre, Etiqueta: etiqueta, Marcada: t.Numero == 1 && !cubierta})
		}
		pintar(w, r, http.StatusOK, ui.SolicitarDetalle(assets.URLCSS, det, s))
	}
}
