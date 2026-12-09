package web

import (
	"context"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strings"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/i18n"
)

// registroEstado captures the status code written by the handler.
type registroEstado struct {
	http.ResponseWriter
	estado int
}

func (r *registroEstado) WriteHeader(codigo int) {
	r.estado = codigo
	r.ResponseWriter.WriteHeader(codigo)
}

// conLog logs the method, path and status of every request.
func conLog(logger *slog.Logger, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &registroEstado{ResponseWriter: w, estado: http.StatusOK}
		siguiente.ServeHTTP(rw, r)
		logger.Info("request", "metodo", r.Method, "ruta", r.URL.Path, "estado", rw.estado)
	})
}

// conTokenEscaneo lets POST /api/scan through without a session if it carries the configured token (header
// X-Maku-Token or Authorization: Bearer; never via query). Without a session or valid token it answers 401.
// With an empty token it does nothing. The token grants access to no other route.
// "directo" is the router without the session filter.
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
			http.Error(w, i18n.T(r.Context(), "browse.http.scan_token"), http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<10) // the event body is ignored
		directo.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxTokenEscaneo, true)))
	})
}

// conRecuperacion turns a handler panic into a 500 without bringing down the process.
func conRecuperacion(logger *slog.Logger, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if err := recover(); err != nil {
				logger.Error("panic recovered", "error", err, "ruta", r.URL.Path)
				http.Error(w, i18n.T(r.Context(), "browse.http.internal"), http.StatusInternalServerError)
			}
		}()
		siguiente.ServeHTTP(w, r)
	})
}
