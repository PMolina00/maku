package web

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/PMolina00/maku/internal/auth"
)

// registroEstado captura el código de estado escrito por el manejador.
type registroEstado struct {
	http.ResponseWriter
	estado int
}

func (r *registroEstado) WriteHeader(codigo int) {
	r.estado = codigo
	r.ResponseWriter.WriteHeader(codigo)
}

// conLog registra método, ruta y estado de cada petición.
func conLog(logger *slog.Logger, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &registroEstado{ResponseWriter: w, estado: http.StatusOK}
		siguiente.ServeHTTP(rw, r)
		logger.Info("petición", "metodo", r.Method, "ruta", r.URL.Path, "estado", rw.estado)
	})
}

// conTokenEscaneo deja pasar POST /api/scan sin sesión si trae el token configurado (cabecera
// X-Maku-Token o Authorization: Bearer; nunca por query). Sin sesión ni token válido responde 401.
// Con token vacío no hace nada. El token no da acceso a ninguna otra ruta.
// «directo» es el router sin el filtro de sesión.
func conTokenEscaneo(token string, a *auth.Auth, directo, siguiente http.Handler) http.Handler {
	if token == "" {
		return siguiente
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/scan" || tieneSesion(a, r) {
			siguiente.ServeHTTP(w, r)
			return
		}
		recibido := r.Header.Get("X-Maku-Token")
		if recibido == "" {
			recibido = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if subtle.ConstantTimeCompare([]byte(recibido), []byte(token)) != 1 {
			http.Error(w, "token de escaneo ausente o incorrecto", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<10) // el cuerpo del evento se ignora
		directo.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxTokenEscaneo, true)))
	})
}

// conRecuperacion convierte un pánico del manejador en un 500 sin tumbar el proceso.
func conRecuperacion(logger *slog.Logger, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				logger.Error("pánico recuperado", "error", err, "ruta", r.URL.Path)
				http.Error(w, "error interno", http.StatusInternalServerError)
			}
		}()
		siguiente.ServeHTTP(w, r)
	})
}
