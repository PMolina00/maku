package web

import (
	"net/http"
	"path/filepath"
	"regexp"
	"strconv"
)

// nombreMiniatura es el único nombre válido de miniatura de episodio: <temporada>x<episodio>.jpg.
var nombreMiniatura = regexp.MustCompile(`^[0-9]{1,4}x[0-9]{1,4}\.jpg$`)

// registrarImg sirve GET /img/{titleID}/poster.jpg, fondo.jpg y ep/<T>x<E>.jpg desde Deps.DirImg.
func registrarImg(mux *http.ServeMux, d Deps) {
	// servir sirve un nombre fijo o, si nombre es "", la miniatura de episodio pedida (validada).
	servir := func(nombre string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, err := strconv.ParseInt(r.PathValue("titleID"), 10, 64)
			if err != nil || id <= 0 || d.DirImg == "" {
				http.NotFound(w, r)
				return
			}
			ruta := filepath.Join(d.DirImg, strconv.FormatInt(id, 10), nombre)
			if nombre == "" {
				archivo := r.PathValue("archivo")
				if !nombreMiniatura.MatchString(archivo) {
					http.NotFound(w, r)
					return
				}
				ruta = filepath.Join(d.DirImg, strconv.FormatInt(id, 10), "ep", archivo)
			}
			w.Header().Set("Cache-Control", "private, max-age=86400")
			http.ServeFile(w, r, ruta)
		}
	}
	mux.HandleFunc("GET /img/{titleID}/poster.jpg", servir("poster.jpg"))
	mux.HandleFunc("GET /img/{titleID}/fondo.jpg", servir("fondo.jpg"))
	mux.HandleFunc("GET /img/{titleID}/ep/{archivo}", servir(""))
}
