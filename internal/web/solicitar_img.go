package web

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// archivoImgTMDB is the only valid name of a cached TMDB image.
var archivoImgTMDB = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.(jpg|png)$`)

// tamsImgTMDB are the allowed TMDB image sizes.
var tamsImgTMDB = map[string]bool{"w185": true, "w342": true, "w500": true, "w780": true, "w1280": true}

// topeDescargaImg limits each TMDB image download (a variable for tests).
var topeDescargaImg = 8 * time.Second

// candadosImg gives per-file exclusion: only requests for the same image wait on each other.
var candadosImg = &candadosPorClave{m: map[string]*candadoClave{}}

type candadoClave struct {
	sync.Mutex
	n int // requests using or waiting on it
}

type candadosPorClave struct {
	mu sync.Mutex
	m  map[string]*candadoClave
}

// bloquear takes the lock for clave and returns the function that releases it (and deletes it if nobody else uses it).
func (c *candadosPorClave) bloquear(clave string) func() {
	c.mu.Lock()
	k := c.m[clave]
	if k == nil {
		k = &candadoClave{}
		c.m[clave] = k
	}
	k.n++
	c.mu.Unlock()
	k.Lock()
	return func() {
		k.Unlock()
		c.mu.Lock()
		if k.n--; k.n == 0 {
			delete(c.m, clave)
		}
		c.mu.Unlock()
	}
}

func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET /solicitar/img/{tam}/{archivo}", func(w http.ResponseWriter, r *http.Request) {
			tam, archivo := r.PathValue("tam"), r.PathValue("archivo")
			if d.TMDB == nil || d.DirImg == "" || !tamsImgTMDB[tam] || !archivoImgTMDB.MatchString(archivo) {
				http.NotFound(w, r)
				return
			}
			ruta := filepath.Join(d.DirImg, "tmdb", tam, archivo)
			// Already-cached files are served without waiting on anyone; only the download is exclusive, per file.
			if _, err := os.Stat(ruta); err != nil {
				soltar := candadosImg.bloquear(tam + "/" + archivo)
				if _, err = os.Stat(ruta); err != nil { // another request may have downloaded it while we waited
					if err = os.MkdirAll(filepath.Dir(ruta), 0o755); err == nil {
						ctx, cancelar := context.WithTimeout(r.Context(), topeDescargaImg)
						err = d.TMDB.DescargarImagen(ctx, tam, "/"+archivo, ruta)
						cancelar()
					}
				}
				soltar()
				if err != nil {
					d.Logger.Warn("TMDB image download", "tam", tam, "archivo", archivo, "err", err)
					http.Error(w, "image not available", http.StatusBadGateway)
					return
				}
			}
			tipo := "image/jpeg"
			if strings.HasSuffix(archivo, ".png") {
				tipo = "image/png"
			}
			w.Header().Set("Content-Type", tipo)
			w.Header().Set("Cache-Control", "private, max-age=604800")
			http.ServeFile(w, r, ruta)
		})
	})
}
