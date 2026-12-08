package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

const notaSolicitudesOff = "Las solicitudes están desactivadas: hace falta TMDB."

var estadosConexion = map[string]string{"conectado": "Conectado", "sin configurar": "Sin configurar", "error": "Error"}

func init() { registrarRutas(registrarAdminConexiones) }

func guion(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// ultimoFallo es el motivo y la fecha de la solicitud fallida más reciente de ese tipo ("" si no hay).
func (d Deps) ultimoFallo(kind string) (string, error) {
	fallidas, err := d.Store.SolicitudesPorEstado("fallida")
	if err != nil {
		return "", fmt.Errorf("solicitudes fallidas: %w", err)
	}
	masRecientes(fallidas)
	for _, s := range fallidas {
		if s.Kind == kind {
			return fmt.Sprintf("%s (%s)", s.Motivo, time.Unix(s.Actualizada, 0).Local().Format("02/01/2006 15:04")), nil
		}
	}
	return "", nil
}

func (d Deps) conexionesVista(ctx context.Context) (ui.ConexionesVista, error) {
	tmdb := ui.ConexionFila{Titulo: "TMDB", Estado: "Sin configurar"}
	if d.TMDB != nil {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		tmdb.Estado, tmdb.URL, tmdb.Version = "Conectado", d.TMDB.Base, "API v3"
		if err := d.TMDB.Comprobar(cctx); err != nil {
			tmdb.Estado, tmdb.UltimoError = "Error", err.Error()
		}
	}
	v := ui.ConexionesVista{}
	var conex []solicitud.Conexion
	if d.Solicitudes != nil {
		conex = d.Solicitudes.Conexiones(ctx)
	} else {
		v.Nota = notaSolicitudesOff
		conex = []solicitud.Conexion{{Nombre: "Radarr", Estado: "sin configurar"}, {Nombre: "Sonarr", Estado: "sin configurar"}}
	}
	filas := []ui.ConexionFila{tmdb}
	for i, c := range conex {
		f := ui.ConexionFila{Titulo: c.Nombre, Estado: estadosConexion[c.Estado], URL: c.URL, Version: c.Version, UltimoError: c.Error}
		if f.UltimoError == "" && d.Solicitudes != nil {
			kind := [...]string{"movie", "show"}[i]
			var err error
			if f.UltimoError, err = d.ultimoFallo(kind); err != nil {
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

// registrarAdminConexiones añade GET /admin/conexiones (permiso "administrar").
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
