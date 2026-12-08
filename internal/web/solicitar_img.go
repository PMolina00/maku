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

// archivoImgTMDB es el único nombre válido de imagen de TMDB cacheada.
var archivoImgTMDB = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\.(jpg|png)$`)

// tamsImgTMDB son los tamaños de imagen de TMDB permitidos.
var tamsImgTMDB = map[string]bool{"w185": true, "w342": true, "w500": true, "w780": true, "w1280": true}

// topeDescargaImg limita cada descarga de imagen de TMDB (variable para los tests).
var topeDescargaImg = 8 * time.Second

// candadosImg da exclusión por archivo: solo esperan entre sí las peticiones de la misma imagen.
var candadosImg = &candadosPorClave{m: map[string]*candadoClave{}}

type candadoClave struct {
	sync.Mutex
	n int // peticiones que lo usan o esperan
}

type candadosPorClave struct {
	mu sync.Mutex
	m  map[string]*candadoClave
}

// bloquear toma el candado de clave y devuelve la función que lo suelta (y lo borra si nadie más lo usa).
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
			// Lo ya cacheado se sirve sin esperar a nadie; solo la descarga va en exclusión, y por archivo.
			if _, err := os.Stat(ruta); err != nil {
				soltar := candadosImg.bloquear(tam + "/" + archivo)
				if _, err = os.Stat(ruta); err != nil { // otra petición pudo bajarla mientras esperábamos
					if err = os.MkdirAll(filepath.Dir(ruta), 0o755); err == nil {
						ctx, cancelar := context.WithTimeout(r.Context(), topeDescargaImg)
						err = d.TMDB.DescargarImagen(ctx, tam, "/"+archivo, ruta)
						cancelar()
					}
				}
				soltar()
				if err != nil {
					d.Logger.Warn("descarga de imagen de TMDB", "tam", tam, "archivo", archivo, "err", err)
					http.Error(w, "imagen no disponible", http.StatusBadGateway)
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
