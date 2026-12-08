package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("POST /admin/solicitudes/{id}/aprobar", exigirPermiso("administrar", aprobarSolicitudPOST(d, false)))
		mux.HandleFunc("POST /admin/solicitudes/{id}/reintentar", exigirPermiso("administrar", aprobarSolicitudPOST(d, true)))
		mux.HandleFunc("POST /admin/solicitudes/{id}/rechazar", exigirPermiso("administrar", rechazarSolicitudPOST(d)))
	})
}

// rechazarSolicitudPOST rechaza la solicitud con el motivo del formulario, que es obligatorio.
func rechazarSolicitudPOST(d Deps) http.HandlerFunc {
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
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "La solicitud no existe"))
			return
		}
		motivo := strings.TrimSpace(r.FormValue("motivo"))
		if motivo == "" {
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, "Indicá el motivo del rechazo"))
			return
		}
		err = d.Solicitudes.Rechazar(r.Context(), id, motivo)
		switch {
		case err == nil:
			http.Redirect(w, r, "/admin/solicitudes", http.StatusSeeOther)
		case errors.Is(err, solicitud.ErrNoExiste):
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "La solicitud no existe"))
		case errors.Is(err, solicitud.ErrEstadoInvalido):
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, "La solicitud ya no se puede rechazar"))
		default:
			errorPagina(w, r, err)
		}
	}
}

// aprobarSolicitudPOST envía la solicitud con Aprobar; con soloFallida (reintentar) exige que esté fallida.
// Si el envío falla responde 502 con la página, que muestra el motivo guardado y no el error del destino.
func aprobarSolicitudPOST(d Deps, soloFallida bool) http.HandlerFunc {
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
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "La solicitud no existe"))
			return
		}
		if soloFallida {
			x, ok, err := d.Store.SolicitudPorID(id)
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			if ok && x.Estado != "fallida" {
				pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, "Solo se pueden reintentar las solicitudes fallidas"))
				return
			}
		}
		err = d.Solicitudes.Aprobar(r.Context(), id)
		switch {
		case err == nil:
			http.Redirect(w, r, "/admin/solicitudes", http.StatusSeeOther)
		case errors.Is(err, solicitud.ErrNoExiste):
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "La solicitud no existe"))
		case errors.Is(err, solicitud.ErrEstadoInvalido):
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, "La solicitud ya no está pendiente ni fallida"))
		default:
			x, ok, errBD := d.Store.SolicitudPorID(id)
			if errBD != nil || !ok || x.Estado != "fallida" {
				errorPagina(w, r, err)
				return
			}
			v, err := d.solicitudesVista()
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			pintar(w, r, http.StatusBadGateway, ui.AdminSolicitudes(assets.URLCSS, v))
		}
	}
}
