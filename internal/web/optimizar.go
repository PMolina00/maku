package web

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/optim"
)

// ColaOptim is what the API needs from the compatible-versions queue (implemented by *optim.Cola).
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

// registrarOptimizar adds POST and GET /api/optimizar/{fileID} (the router enforces the session).
// Both require the "administrar" permission: preparing a version keeps ffmpeg busy for a long time.
func registrarOptimizar(mux *http.ServeMux, d Deps) {
	// resolver validates fileID and its path; it returns ok=false if it already responded with an error.
	resolver := func(w http.ResponseWriter, r *http.Request) (id int64, ruta string, dur float64, ok bool) {
		if d.Optim == nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.optim_unavailable"), http.StatusServiceUnavailable)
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
			d.Logger.Warn("optimize rejected", "id", id, "error", err)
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
			http.Error(w, i18n.T(r.Context(), "browse.http.origin"), http.StatusForbidden)
			return
		}
		id, ruta, dur, ok := resolver(w, r)
		if !ok {
			return
		}
		ss, err := d.Store.StreamsDeFile(id)
		if err != nil {
			d.Logger.Error("optimize", "id", id, "error", err)
			http.Error(w, i18n.T(r.Context(), "browse.http.internal"), http.StatusInternalServerError)
			return
		}
		hayVideo := false
		for _, s := range ss {
			hayVideo = hayVideo || (s.Type == "v" && s.Codec != "mjpeg" && s.Codec != "png")
		}
		if !hayVideo {
			http.Error(w, i18n.T(r.Context(), "browse.http.no_video"), http.StatusConflict)
			return
		}
		d.Optim.Encolar(optim.Trabajo{FileID: id, Entrada: ruta, Duracion: dur})
		responder(w, http.StatusAccepted, id, ruta)
	}))
}

// puedeOptimizar reports whether the request's account may prepare compatible versions.
func puedeOptimizar(r *http.Request) bool {
	c, _ := cuentaDe(r)
	return visitanteDeCuenta(c).Administrar
}
