package web

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/subs"
)

type subJSON struct {
	Idx     int64  `json:"idx"`
	Formato string `json:"formato"`
	Idioma  string `json:"idioma"`
	Titulo  string `json:"titulo"`
	Defecto bool   `json:"defecto"`
	Forzado bool   `json:"forzado"`
}

// pistasSubs lists the file's subtitle tracks; empty if there are none or they are unavailable.
func pistasSubs(ctx context.Context, d Deps, id int64) []subJSON {
	out := []subJSON{}
	if d.Subs == nil {
		return out
	}
	ss, err := d.Store.StreamsDeFile(id)
	if err != nil {
		return out
	}
	for _, p := range subs.Pistas(ss) {
		out = append(out, subJSON{p.Idx, p.Formato, p.Lang, p.Title, p.Default, p.Forced})
	}
	// External ones next to the video (only from the file's own directory, already validated against the roots).
	if f, err := d.Store.ObtenerFile(id); err == nil {
		if ruta, err := dentroDeRaices(f.Path, d.Raices); err == nil {
			for k, e := range subs.Externos(ruta) {
				out = append(out, subJSON{int64(subs.IdxExterno + k), "ass", e.Idioma, tituloExterno(ctx, e), false, e.Forzado})
			}
		}
	}
	return out
}

var tiposSubs = map[string]string{
	".ass": "text/plain; charset=utf-8", ".vtt": "text/vtt; charset=utf-8", ".sup": "application/octet-stream",
	".vob.json": "application/json",
}

var tiposFuente = map[string]string{
	".ttf": "font/ttf", ".otf": "font/otf", ".ttc": "font/collection", ".woff": "font/woff", ".woff2": "font/woff2",
}

// registrarSubs adds GET /subs/{fileID}/... (the router enforces the session).
func registrarSubs(mux *http.ServeMux, d Deps) {
	var mu sync.Mutex // serializes on-demand extractions

	// directorio ensures extraction and returns the file's directory; "" if it already responded with an error.
	directorio := func(w http.ResponseWriter, r *http.Request) string {
		if d.Subs == nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.subs_unavailable"), http.StatusServiceUnavailable)
			return ""
		}
		id, err := strconv.ParseInt(r.PathValue("fileID"), 10, 64)
		if err != nil || id <= 0 {
			http.NotFound(w, r)
			return ""
		}
		f, err := d.Store.ObtenerFile(id)
		if err != nil {
			http.NotFound(w, r)
			return ""
		}
		ruta, err := dentroDeRaices(f.Path, d.Raices)
		if err != nil {
			d.Logger.Warn("subs rejected", "id", id, "error", err)
			http.NotFound(w, r)
			return ""
		}
		ss, err := d.Store.StreamsDeFile(id)
		if err == nil {
			dir := filepath.Join(d.Subs.Dir, strconv.FormatInt(id, 10))
			mu.Lock()
			err = subs.Asegurar(r.Context(), d.Subs.Ejecutor, d.Subs.FFmpeg, ruta, ss, dir)
			mu.Unlock()
			if err == nil {
				return dir
			}
		}
		d.Logger.Error("subs", "id", id, "error", err)
		http.Error(w, i18n.T(r.Context(), "browse.http.subs_extract"), http.StatusInternalServerError)
		return ""
	}

	mux.HandleFunc("GET /subs/{fileID}/{archivo}", func(w http.ResponseWriter, r *http.Request) {
		nombre := r.PathValue("archivo")
		var tipo string
		if nombre == "fonts.json" {
			tipo = "application/json"
		} else {
			ext := filepath.Ext(nombre)
			if strings.HasSuffix(nombre, ".vob.json") {
				ext = ".vob.json"
			}
			base := strings.TrimSuffix(nombre, ext)
			if _, err := strconv.ParseUint(base, 10, 32); err != nil || tiposSubs[ext] == "" {
				http.NotFound(w, r)
				return
			}
			tipo = tiposSubs[ext]
		}
		dir := directorio(w, r)
		if dir == "" {
			return
		}
		w.Header().Set("Content-Type", tipo)
		w.Header().Set("Cache-Control", "private, max-age=3600")
		http.ServeFile(w, r, filepath.Join(dir, nombre))
	})

	mux.HandleFunc("GET /subs/{fileID}/font/{name}", func(w http.ResponseWriter, r *http.Request) {
		nombre := r.PathValue("name")
		tipo := tiposFuente[strings.ToLower(filepath.Ext(nombre))]
		if tipo == "" || nombre != filepath.Base(nombre) || strings.ContainsAny(nombre, `/\`) || strings.Contains(nombre, "..") {
			http.NotFound(w, r)
			return
		}
		dir := directorio(w, r)
		if dir == "" {
			return
		}
		var lista []string
		b, err := os.ReadFile(filepath.Join(dir, "fonts.json"))
		if err != nil || json.Unmarshal(b, &lista) != nil || !slices.Contains(lista, nombre) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", tipo)
		w.Header().Set("Cache-Control", "private, max-age=86400")
		http.ServeFile(w, r, filepath.Join(dir, "fonts", nombre))
	})
}

// tituloExterno is subs.Externo.Titulo in the locale of the request.
func tituloExterno(ctx context.Context, e subs.Externo) string {
	t := i18n.T(ctx, "browse.subs.external")
	if e.Sordos {
		t += " · SDH"
	}
	if e.Forzado {
		t += " · " + i18n.T(ctx, "browse.subs.forced")
	}
	return t
}
