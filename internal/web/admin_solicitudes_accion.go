package web

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/i18n"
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

// rechazarSolicitudPOST rejects the request with the form's reason, which is required.
func rechazarSolicitudPOST(d Deps) http.HandlerFunc {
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
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.not_found")))
			return
		}
		motivo := strings.TrimSpace(r.FormValue("motivo"))
		if motivo == "" {
			pintar(w, r, http.StatusBadRequest, ui.Error(assets.URLCSS, http.StatusBadRequest, i18n.T(r.Context(), "requests.err.reason_required")))
			return
		}
		err = d.Solicitudes.Rechazar(r.Context(), id, motivo)
		switch {
		case err == nil:
			http.Redirect(w, r, "/admin/solicitudes", http.StatusSeeOther)
		case errors.Is(err, solicitud.ErrNoExiste):
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.not_found")))
		case errors.Is(err, solicitud.ErrEstadoInvalido):
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, i18n.T(r.Context(), "requests.err.cannot_reject")))
		default:
			errorPagina(w, r, err)
		}
	}
}

// aprobarSolicitudPOST sends the request with Aprobar; with soloFallida (retry) it requires the request to be failed.
// If sending fails it answers 502 with the page, which shows the stored reason and not the destination's error.
func aprobarSolicitudPOST(d Deps, soloFallida bool) http.HandlerFunc {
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
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.not_found")))
			return
		}
		if soloFallida {
			x, ok, err := d.Store.SolicitudPorID(id)
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			if ok && x.Estado != "fallida" {
				pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, i18n.T(r.Context(), "requests.err.only_failed")))
				return
			}
		}
		err = d.Solicitudes.Aprobar(r.Context(), id)
		switch {
		case err == nil:
			http.Redirect(w, r, "/admin/solicitudes", http.StatusSeeOther)
		case errors.Is(err, solicitud.ErrNoExiste):
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.not_found")))
		case errors.Is(err, solicitud.ErrEstadoInvalido):
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, i18n.T(r.Context(), "requests.err.no_longer_open")))
		default:
			x, ok, errBD := d.Store.SolicitudPorID(id)
			if errBD != nil || !ok || x.Estado != "fallida" {
				errorPagina(w, r, err)
				return
			}
			v, err := d.solicitudesVista(r.Context())
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			pintar(w, r, http.StatusBadGateway, ui.AdminSolicitudes(assets.URLCSS, v))
		}
	}
}
