package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("POST /solicitudes/{id}/reintentar", reintentarSolicitudPOST(d))
	})
}

// reintentarSolicitudPOST resends a failed request with Aprobar. Its owner or an account with "administrar"
// may use it. It redirects to /solicitudes whether the request ends up sent or failed.
func reintentarSolicitudPOST(d Deps) http.HandlerFunc {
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
		x, ok, err := d.Store.SolicitudPorID(id)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		if !ok {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.not_found")))
			return
		}
		c, _ := cuentaDe(r)
		if c.ID != x.CuentaID && !visitanteDeCuenta(c).Administrar {
			pintar(w, r, http.StatusForbidden, ui.Error(assets.URLCSS, http.StatusForbidden, i18n.T(r.Context(), "requests.err.retry_forbidden")))
			return
		}
		if x.Estado != "fallida" {
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, i18n.T(r.Context(), "requests.err.only_failed")))
			return
		}
		err = d.Solicitudes.Aprobar(r.Context(), id)
		switch {
		case err == nil:
		case errors.Is(err, solicitud.ErrNoExiste):
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "requests.err.not_found")))
			return
		case errors.Is(err, solicitud.ErrEstadoInvalido):
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, i18n.T(r.Context(), "requests.err.no_longer_failed")))
			return
		default:
			// Sending failed again: it stays failed and we return to the list.
			d.Logger.Warn("request retry failed", "id", id, "err", err)
			y, ok, errBD := d.Store.SolicitudPorID(id)
			if errBD != nil || !ok || y.Estado != "fallida" {
				errorPagina(w, r, err)
				return
			}
		}
		http.Redirect(w, r, "/solicitudes", http.StatusSeeOther)
	}
}
