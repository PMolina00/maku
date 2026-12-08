package web

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("POST /solicitudes/{id}/reintentar", reintentarSolicitudPOST(d))
	})
}

// reintentarSolicitudPOST reenvía una solicitud fallida con Aprobar. La puede usar su dueña
// o una cuenta con "administrar". Redirige a /solicitudes quede enviada o fallida.
func reintentarSolicitudPOST(d Deps) http.HandlerFunc {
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
		x, ok, err := d.Store.SolicitudPorID(id)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		if !ok {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "La solicitud no existe"))
			return
		}
		c, _ := cuentaDe(r)
		if c.ID != x.CuentaID && !visitanteDeCuenta(c).Administrar {
			pintar(w, r, http.StatusForbidden, ui.Error(assets.URLCSS, http.StatusForbidden, "No tenés permiso para reintentar esta solicitud."))
			return
		}
		if x.Estado != "fallida" {
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, "Solo se pueden reintentar las solicitudes fallidas"))
			return
		}
		err = d.Solicitudes.Aprobar(r.Context(), id)
		switch {
		case err == nil:
		case errors.Is(err, solicitud.ErrNoExiste):
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, "La solicitud no existe"))
			return
		case errors.Is(err, solicitud.ErrEstadoInvalido):
			pintar(w, r, http.StatusConflict, ui.Error(assets.URLCSS, http.StatusConflict, "La solicitud ya no está fallida"))
			return
		default:
			// El envío volvió a fallar: queda fallida y se vuelve a la lista.
			d.Logger.Warn("reintento de solicitud fallido", "id", id, "err", err)
			y, ok, errBD := d.Store.SolicitudPorID(id)
			if errBD != nil || !ok || y.Estado != "fallida" {
				errorPagina(w, r, err)
				return
			}
		}
		http.Redirect(w, r, "/solicitudes", http.StatusSeeOther)
	}
}
