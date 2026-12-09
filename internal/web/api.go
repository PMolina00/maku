package web

import "net/http"

// registrarAPI registers the JSON API endpoints (the router enforces the session).
func registrarAPI(mux *http.ServeMux, d Deps) {
	escanear := func(w http.ResponseWriter, _ *http.Request) {
		if d.PedirEscaneo == nil {
			http.Error(w, "scanner not available", http.StatusServiceUnavailable)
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
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		if porTokenEscaneo(r) {
			escanear(w, r)
			return
		}
		conPermiso(w, r)
	})
}
