// Package web holds the HTTP router and its middlewares.
package web

import (
	"log/slog"
	"net/http"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/session"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// Deps groups the router's dependencies.
type Deps struct {
	Logger    *slog.Logger
	Auth      *auth.Auth
	Store     *store.Store
	Raices    []string
	ClaveHMAC []byte

	// PedirEscaneo requests a library scan; if nil, POST /api/scan responds 503.
	PedirEscaneo func()

	// TokenEscaneo, if not empty, allows POST /api/scan without a session using this token in the header.
	TokenEscaneo string

	// Sesiones manages HLS playback; if nil, /api/play and /stream respond 503.
	Sesiones *session.Gestor

	// Subs serves subtitles and fonts (extracting on demand); if nil, /subs responds 503.
	Subs *scan.OpcionesSubs

	// Optim is the compatible-versions queue; if nil, /api/optimizar responds 503.
	Optim ColaOptim

	// DirImg is the posters and backdrops directory (<dir_datos>/img); empty = /img responds 404.
	DirImg string

	// TMDB is the client for manual identification; nil = TMDB disabled.
	TMDB *meta.Cliente

	// Admin is the data behind /admin; if nil, its sections say "Not available".
	Admin *AdminDeps

	// Solicitudes is the requests service; nil = feature disabled and its routes respond 503.
	Solicitudes *solicitud.Servicio
}

// rutasSolicitudes are the request routes that respond 503 while Deps.Solicitudes is nil.
var rutasSolicitudes = []string{"/solicitudes", "/api/solicitudes", "/api/solicitudes/"}

// registrarSolicitudesDesactivadas responds 503 on the request routes if the service is nil.
func registrarSolicitudesDesactivadas(mux *http.ServeMux, d Deps) {
	if d.Solicitudes != nil {
		return
	}
	for _, ruta := range rutasSolicitudes {
		mux.HandleFunc(ruta, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, i18n.T(r.Context(), "browse.http.requests_disabled"), http.StatusServiceUnavailable)
		})
	}
}

// NuevoRouter returns the main HTTP handler with logging, panic recovery and mandatory session
// (except /healthz, /login, /idioma, /assets/* and /file/*, which their own handler decides: session or token).
func NuevoRouter(d Deps) http.Handler {
	logger, a := d.Logger, d.Auth
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	registrarAuth(mux, a)
	registrarIdioma(mux)
	registrarFile(mux, d)
	registrarPaginas(mux, d.Store)
	registrarAPI(mux, d)
	registrarProgreso(mux, d.Store)
	registrarStream(mux, d)
	registrarSubs(mux, d)
	registrarOptimizar(mux, d)
	registrarImg(mux, d)
	registrarAdmin(mux, d)
	registrarIdentificar(mux, d)
	registrarLista(mux, d.Store)
	registrarSolicitudesDesactivadas(mux, d)
	for _, f := range rutasRegistradas {
		f(mux, d)
	}
	return envolver(logger, conIdioma(conOrigen(conTokenEscaneo(d.TokenEscaneo, a, mux, exigirSesion(a, mux)))))
}

// envolver applies the middlewares: logging is outermost so 500s are logged too.
func envolver(logger *slog.Logger, h http.Handler) http.Handler {
	return conLog(logger, conRecuperacion(logger, conCabeceras(h)))
}

// conCabeceras sets basic hardening headers on every response (no Content-Security-Policy yet,
// see SECURITY.md).
func conCabeceras(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := w.Header()
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "same-origin")
		h.ServeHTTP(w, r)
	})
}
