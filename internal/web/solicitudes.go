package web

import (
	"net/http"

	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// GET /solicitudes lists the session account's requests, newest first.
func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET /solicitudes", func(w http.ResponseWriter, r *http.Request) {
			c, _ := cuentaDe(r)
			lista, err := d.Store.SolicitudesDeCuenta(c.ID)
			if err != nil {
				errorPagina(w, r, err)
				return
			}
			admin := ui.VisitanteDe(r.Context()).Administrar
			filas := make([]ui.SolicitudVista, len(lista))
			for i, s := range lista {
				var id int64
				if s.Estado == "disponible" {
					id, _, _ = d.Store.TituloPorTMDB(s.Kind, s.TMDBID)
				}
				filas[i] = ui.NuevaSolicitudVista(r.Context(), s.Titulo, s.Anio, s.Kind, s.Estado, s.Motivo, s.Creada, id, admin)
				filas[i].ID = s.ID
				filas[i].Reintentar = s.Estado == "fallida"
				filas[i].Temporadas = ui.TextoTemporadas(r.Context(), s.Kind, s.Temporadas)
			}
			pintar(w, r, http.StatusOK, ui.Solicitudes(assets.URLCSS, filas))
		})
	})
}
