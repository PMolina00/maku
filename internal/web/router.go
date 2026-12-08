// Package web contiene el router HTTP y sus middlewares.
package web

import (
	"log/slog"
	"net/http"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/session"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// Deps agrupa las dependencias del router.
type Deps struct {
	Logger    *slog.Logger
	Auth      *auth.Auth
	Store     *store.Store
	Raices    []string
	ClaveHMAC []byte

	// PedirEscaneo solicita un escaneo de la biblioteca; si es nil, POST /api/scan responde 503.
	PedirEscaneo func()

	// TokenEscaneo, si no está vacío, permite POST /api/scan sin sesión con ese token en la cabecera.
	TokenEscaneo string

	// Sesiones gestiona las reproducciones HLS; si es nil, /api/play y /stream responden 503.
	Sesiones *session.Gestor

	// Subs permite servir subtítulos y fuentes (extrae bajo demanda); si es nil, /subs responde 503.
	Subs *scan.OpcionesSubs

	// Optim es la cola de versiones compatibles; si es nil, /api/optimizar responde 503.
	Optim ColaOptim

	// DirImg es el directorio de pósters y fondos (<dir_datos>/img); vacío = /img responde 404.
	DirImg string

	// TMDB es el cliente para identificar a mano; nil = TMDB desactivado.
	TMDB *meta.Cliente

	// Admin son los datos de /admin; si es nil, sus secciones dicen "No disponible".
	Admin *AdminDeps

	// Solicitudes es el servicio de solicitudes; nil = función desactivada y sus rutas responden 503.
	Solicitudes *solicitud.Servicio
}

// rutasSolicitudes son las rutas de solicitudes que responden 503 mientras Deps.Solicitudes es nil.
var rutasSolicitudes = []string{"/solicitudes", "/api/solicitudes", "/api/solicitudes/"}

// registrarSolicitudesDesactivadas responde 503 en las rutas de solicitudes si el servicio es nil.
func registrarSolicitudesDesactivadas(mux *http.ServeMux, d Deps) {
	if d.Solicitudes != nil {
		return
	}
	for _, ruta := range rutasSolicitudes {
		mux.HandleFunc(ruta, func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "Las solicitudes están desactivadas en este servidor.", http.StatusServiceUnavailable)
		})
	}
}

// NuevoRouter devuelve el manejador HTTP principal con log, recuperación de pánicos y sesión obligatoria
// (salvo /healthz, /login, /assets/* y /file/*, que decide su propio manejador: sesión o token).
func NuevoRouter(d Deps) http.Handler {
	logger, a := d.Logger, d.Auth
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok"))
	})
	registrarAuth(mux, a)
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
	return envolver(logger, conTokenEscaneo(d.TokenEscaneo, a, mux, exigirSesion(a, mux)))
}

// envolver aplica los middlewares: el log queda fuera para registrar también los 500.
func envolver(logger *slog.Logger, h http.Handler) http.Handler {
	return conLog(logger, conRecuperacion(logger, h))
}
