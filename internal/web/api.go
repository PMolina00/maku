package web

import "net/http"

// registrarAPI registra los endpoints de la API JSON (la sesión la exige el router).
func registrarAPI(mux *http.ServeMux, d Deps) {
	escanear := func(w http.ResponseWriter, _ *http.Request) {
		if d.PedirEscaneo == nil {
			http.Error(w, "escáner no disponible", http.StatusServiceUnavailable)
			return
		}
		d.PedirEscaneo()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"estado":"en cola"}`))
	}
	conPermiso := exigirPermiso("administrar", escanear)
	// Con sesión exige el permiso administrar; con el token de escaneo (sin sesión) basta el token.
	mux.HandleFunc("POST /api/scan", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		if porTokenEscaneo(r) {
			escanear(w, r)
			return
		}
		conPermiso(w, r)
	})
}
