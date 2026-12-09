package web

import (
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

const maxResueltas = 50

func init() { registrarRutas(registrarAdminSolicitudes) }

// masRecientes sorts by 'actualizada' descending (ties broken by id).
func masRecientes(l []store.Solicitud) {
	slices.SortStableFunc(l, func(a, b store.Solicitud) int {
		if a.Actualizada != b.Actualizada {
			return int(b.Actualizada - a.Actualizada)
		}
		return int(b.ID - a.ID)
	})
}

// filasSolicitudes resolves the username of each request.
func filasSolicitudes(st *store.Store, l []store.Solicitud) ([]ui.SolicitudFila, error) {
	usuarios := map[int64]string{}
	filas := make([]ui.SolicitudFila, 0, len(l))
	for _, s := range l {
		nombre, ok := usuarios[s.CuentaID]
		if !ok {
			c, _, err := st.CuentaPorID(s.CuentaID)
			if err != nil {
				return nil, fmt.Errorf("account of request %d: %w", s.ID, err)
			}
			nombre = c.Usuario
			usuarios[s.CuentaID] = nombre
		}
		filas = append(filas, ui.SolicitudFila{ID: s.ID, Usuario: nombre, Titulo: s.Titulo, Estado: s.Estado, Motivo: s.Motivo,
			Temporadas: ui.TextoTemporadas(s.Kind, s.Temporadas), Actualizada: time.Unix(s.Actualizada, 0).Local().Format("2006-01-02 15:04")})
	}
	return filas, nil
}

func (d Deps) solicitudesVista() (ui.SolicitudesVista, error) {
	var v ui.SolicitudesVista
	abiertas, err := d.Store.SolicitudesPorEstado("pendiente", "fallida")
	if err != nil {
		return v, fmt.Errorf("open requests: %w", err)
	}
	resueltas, err := d.Store.SolicitudesPorEstado("enviada", "disponible", "rechazada")
	if err != nil {
		return v, fmt.Errorf("resolved requests: %w", err)
	}
	masRecientes(abiertas)
	masRecientes(resueltas)
	if len(resueltas) > maxResueltas {
		resueltas = resueltas[:maxResueltas]
	}
	if v.Abiertas, err = filasSolicitudes(d.Store, abiertas); err != nil {
		return v, err
	}
	if v.Resueltas, err = filasSolicitudes(d.Store, resueltas); err != nil {
		return v, err
	}
	return v, nil
}

// registrarAdminSolicitudes adds GET /admin/solicitudes ("administrar" permission).
func registrarAdminSolicitudes(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin/solicitudes", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		v, err := d.solicitudesVista()
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		pintar(w, r, http.StatusOK, ui.AdminSolicitudes(assets.URLCSS, v))
	}))
}
