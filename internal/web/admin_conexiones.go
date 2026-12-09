package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// estadosConexion maps the state reported by solicitud.Conexion to its message key.
var estadosConexion = map[string]string{"conectado": "requests.conn.connected", "sin configurar": "requests.conn.not_configured", "error": "requests.conn.error"}

func init() { registrarRutas(registrarAdminConexiones) }

func guion(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// ultimoFallo is the reason and date of the most recent failed request of that type ("" if none).
func (d Deps) ultimoFallo(ctx context.Context, kind string) (string, error) {
	fallidas, err := d.Store.SolicitudesPorEstado("fallida")
	if err != nil {
		return "", fmt.Errorf("failed requests: %w", err)
	}
	masRecientes(fallidas)
	for _, s := range fallidas {
		if s.Kind == kind {
			return fmt.Sprintf("%s (%s)", s.Motivo, i18n.FechaMinutos(ctx, time.Unix(s.Actualizada, 0).Local())), nil
		}
	}
	return "", nil
}

func (d Deps) conexionesVista(ctx context.Context) (ui.ConexionesVista, error) {
	tmdb := ui.ConexionFila{Titulo: "TMDB", Estado: i18n.T(ctx, "requests.conn.not_configured")}
	if d.TMDB != nil {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		tmdb.Estado, tmdb.URL, tmdb.Version = i18n.T(ctx, "requests.conn.connected"), d.TMDB.Base, "API v3"
		if err := d.TMDB.Comprobar(cctx); err != nil {
			tmdb.Estado, tmdb.UltimoError = i18n.T(ctx, "requests.conn.error"), err.Error()
		}
	}
	v := ui.ConexionesVista{}
	var conex []solicitud.Conexion
	if d.Solicitudes != nil {
		conex = d.Solicitudes.Conexiones(ctx)
	} else {
		v.Nota = i18n.T(ctx, "requests.admin.conn.off")
		conex = []solicitud.Conexion{{Nombre: "Radarr", Estado: "sin configurar"}, {Nombre: "Sonarr", Estado: "sin configurar"}}
	}
	filas := []ui.ConexionFila{tmdb}
	for i, c := range conex {
		f := ui.ConexionFila{Titulo: c.Nombre, Estado: i18n.T(ctx, estadosConexion[c.Estado]), URL: c.URL, Version: c.Version, UltimoError: c.Error}
		if f.UltimoError == "" && d.Solicitudes != nil {
			kind := [...]string{"movie", "show"}[i]
			var err error
			if f.UltimoError, err = d.ultimoFallo(ctx, kind); err != nil {
				return v, err
			}
		}
		filas = append(filas, f)
	}
	for i := range filas {
		filas[i].URL, filas[i].Version, filas[i].UltimoError = guion(filas[i].URL), guion(filas[i].Version), guion(filas[i].UltimoError)
	}
	v.Filas = filas
	return v, nil
}

// registrarAdminConexiones adds GET /admin/conexiones ("administrar" permission).
func registrarAdminConexiones(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin/conexiones", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		v, err := d.conexionesVista(r.Context())
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		pintar(w, r, http.StatusOK, ui.AdminConexiones(assets.URLCSS, v))
	}))
}
