package web

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/PMolina00/maku/internal/auth"
)

// tiposVideo fija el Content-Type por extensión (el del sistema puede faltar).
var tiposVideo = map[string]string{
	".mkv": "video/x-matroska", ".mp4": "video/mp4", ".m4v": "video/mp4",
	".avi": "video/x-msvideo", ".webm": "video/webm",
}

// dentroDeRaices resuelve symlinks y devuelve la ruta real si está bajo alguna raíz.
func dentroDeRaices(ruta string, raices []string) (string, error) {
	real, err := filepath.EvalSymlinks(ruta)
	if err != nil {
		return "", fmt.Errorf("resolviendo %q: %w", ruta, err)
	}
	for _, r := range raices {
		rr, err := filepath.EvalSymlinks(r)
		if err != nil {
			continue
		}
		if strings.HasPrefix(real, strings.TrimRight(rr, string(filepath.Separator))+string(filepath.Separator)) {
			return real, nil
		}
	}
	return "", fmt.Errorf("la ruta %q queda fuera de las raíces", ruta)
}

// recursoExterno es lo que firma el token del enlace externo: el archivo y la cuenta que lo pidió.
func recursoExterno(fileID, cuentaID int64) string {
	return "/file/" + strconv.FormatInt(fileID, 10) + "?c=" + strconv.FormatInt(cuentaID, 10)
}

// enlaceExterno devuelve /file/{id}?c={cuenta}&t={token}, válido hasta exp mientras la cuenta siga activa.
func enlaceExterno(clave []byte, fileID, cuentaID int64, exp time.Time) string {
	return recursoExterno(fileID, cuentaID) + "&t=" + auth.Firmar(clave, recursoExterno(fileID, cuentaID), exp)
}

// tokenExternoValido comprueba la firma (archivo, cuenta y caducidad) y que la cuenta exista y siga activa:
// desactivar o borrar una cuenta invalida al momento los enlaces que emitió.
func tokenExternoValido(d Deps, r *http.Request, fileID int64) bool {
	q := r.URL.Query()
	cid, err := strconv.ParseInt(q.Get("c"), 10, 64)
	if err != nil || cid <= 0 || !auth.VerificarToken(d.ClaveHMAC, recursoExterno(fileID, cid), q.Get("t"), time.Now()) {
		return false
	}
	c, ok, err := d.Store.CuentaPorID(cid)
	if err != nil {
		d.Logger.Error("file: comprobar cuenta del enlace", "cuenta", cid, "error", err)
		return false
	}
	return ok && c.Activa
}

// registrarFile añade GET /file/{id} (y HEAD): sesión o enlace firmado ?c=&t= de una cuenta activa.
func registrarFile(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /file/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil || id <= 0 {
			http.NotFound(w, r)
			return
		}
		if !tieneSesion(d.Auth, r) && !tokenExternoValido(d, r, id) {
			http.Error(w, "no autorizado", http.StatusUnauthorized)
			return
		}
		f, err := d.Store.ObtenerFile(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		ruta, err := dentroDeRaices(f.Path, d.Raices)
		if err != nil {
			d.Logger.Warn("file rechazado", "id", id, "error", err)
			http.NotFound(w, r)
			return
		}
		fh, err := os.Open(ruta)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer fh.Close()
		st, err := fh.Stat()
		if err != nil || st.IsDir() {
			http.NotFound(w, r)
			return
		}
		if tipo, ok := tiposVideo[strings.ToLower(filepath.Ext(ruta))]; ok {
			w.Header().Set("Content-Type", tipo)
		}
		http.ServeContent(w, r, filepath.Base(ruta), st.ModTime(), fh)
	})
}
