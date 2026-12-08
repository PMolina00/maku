package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/optim"
)

// ColaOptim es lo que la API necesita de la cola de versiones compatibles (la implementa *optim.Cola).
type ColaOptim interface {
	Estado(fileID int64, entrada string) optim.Estado
	Encolar(optim.Trabajo)
}

type optimJSON struct {
	Fase       string  `json:"fase"`
	Porcentaje float64 `json:"porcentaje"`
	Error      string  `json:"error"`
}

func estadoOptim(c ColaOptim, id int64, ruta string) *optimJSON {
	e := c.Estado(id, ruta)
	return &optimJSON{e.Fase, e.Porcentaje, e.Error}
}

// registrarOptimizar añade POST y GET /api/optimizar/{fileID} (la sesión la exige el router).
// Ambas exigen el permiso "administrar": preparar una versión ocupa ffmpeg durante mucho tiempo.
func registrarOptimizar(mux *http.ServeMux, d Deps) {
	// resolver valida fileID y su ruta; devuelve ok=false si ya respondió con error.
	resolver := func(w http.ResponseWriter, r *http.Request) (id int64, ruta string, dur float64, ok bool) {
		if d.Optim == nil {
			http.Error(w, "optimización no disponible", http.StatusServiceUnavailable)
			return
		}
		id, err := strconv.ParseInt(r.PathValue("fileID"), 10, 64)
		if err != nil || id <= 0 {
			http.NotFound(w, r)
			return
		}
		f, err := d.Store.ObtenerFile(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if ruta, err = dentroDeRaices(f.Path, d.Raices); err != nil {
			d.Logger.Warn("optimizar rechazado", "id", id, "error", err)
			http.NotFound(w, r)
			return
		}
		return id, ruta, f.Duration, true
	}
	responder := func(w http.ResponseWriter, codigo int, id int64, ruta string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(codigo)
		_ = json.NewEncoder(w).Encode(estadoOptim(d.Optim, id, ruta))
	}
	mux.HandleFunc("GET /api/optimizar/{fileID}", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		if id, ruta, _, ok := resolver(w, r); ok {
			responder(w, http.StatusOK, id, ruta)
		}
	}))
	mux.HandleFunc("POST /api/optimizar/{fileID}", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, "origen no permitido", http.StatusForbidden)
			return
		}
		id, ruta, dur, ok := resolver(w, r)
		if !ok {
			return
		}
		ss, err := d.Store.StreamsDeFile(id)
		if err != nil {
			d.Logger.Error("optimizar", "id", id, "error", err)
			http.Error(w, "error interno", http.StatusInternalServerError)
			return
		}
		hayVideo := false
		for _, s := range ss {
			hayVideo = hayVideo || (s.Type == "v" && s.Codec != "mjpeg" && s.Codec != "png")
		}
		if !hayVideo {
			http.Error(w, "el archivo no tiene vídeo que preparar", http.StatusConflict)
			return
		}
		d.Optim.Encolar(optim.Trabajo{FileID: id, Entrada: ruta, Duracion: dur})
		responder(w, http.StatusAccepted, id, ruta)
	}))
}

// puedeOptimizar indica si la cuenta de la petición puede preparar versiones compatibles.
func puedeOptimizar(r *http.Request) bool {
	c, _ := cuentaDe(r)
	return visitanteDeCuenta(c).Administrar
}
