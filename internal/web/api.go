package web

import (
	"net/http"

	"github.com/PMolina00/maku/internal/i18n"
)

// registrarAPI registers the JSON API endpoints (the router enforces the session).
func registrarAPI(mux *http.ServeMux, d Deps) {
	escanear := func(w http.ResponseWriter, r *http.Request) {
		if d.PedirEscaneo == nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.scanner_unavailable"), http.StatusServiceUnavailable)
			return
		}
		d.PedirEscaneo()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"estado":"en cola"}`))
	}
	conPermiso := exigirPermiso("administrar", escanear)
	// With a session it requires the administrar permission; with the scan token (no session) the token is enough.
	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "browse.http.origin"), http.StatusForbidden)
			return
		}
		if porTokenEscaneo(r) {
			escanear(w, r)
			return
		}
		conPermiso(w, r)
	})
}
