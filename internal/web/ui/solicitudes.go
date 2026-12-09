package ui

import (
	"context"
	"strings"
	"time"

	"github.com/PMolina00/maku/internal/i18n"
)

// SolicitudVista is a row of the My requests page.
type SolicitudVista struct {
	Titulo, Tipo, Estado, Fecha string
	Anio                        int
	Motivo, Detalle             string // rejection reason and technical detail (admins only)
	TituloID                    int64  // details page id; 0 if there is no link
	ID                          int64  // request id
	Reintentar                  bool   // shows the Retry button (own failed request)
	Temporadas                  string // seasons text of a series; empty if not applicable
}

// estadosSolicitud lists the stored request statuses.
// The labels live in the locale files under requests.status.<stored status>.
var estadosSolicitud = []string{"pendiente", "enviada", "disponible", "rechazada", "fallida"}

// EtiquetaEstadoSolicitud returns the display label of a stored status (the status itself if unknown).
func EtiquetaEstadoSolicitud(ctx context.Context, estado string) string {
	for _, clave := range estadosSolicitud {
		if clave == estado {
			return tr(ctx, "requests.status."+clave)
		}
	}
	return estado
}

// claseEstadoSolicitud returns the CSS modifier of a status (stored value or display label); empty if unknown.
func claseEstadoSolicitud(estado string) string {
	e := strings.ToLower(strings.TrimSpace(estado))
	for _, clave := range estadosSolicitud {
		if e == clave {
			return "mk-estado-" + clave
		}
		for _, l := range i18n.Locales {
			if e == strings.ToLower(l.T("requests.status."+clave)) {
				return "mk-estado-" + clave
			}
		}
	}
	return ""
}

// NuevaSolicitudVista builds the row with the status label, the readable type and the date (creada in Unix seconds).
// motivo carries the reason of a rejected request or the detail of a failed one (admins only); tituloID is the details page of an available one (0 if unresolved).
func NuevaSolicitudVista(ctx context.Context, titulo string, anio int, kind, estado, motivo string, creada, tituloID int64, admin bool) SolicitudVista {
	tipo := tr(ctx, "requests.kind.show")
	if kind == "movie" {
		tipo = tr(ctx, "requests.kind.movie")
	}
	texto := EtiquetaEstadoSolicitud(ctx, estado)
	v := SolicitudVista{Titulo: titulo, Anio: anio, Tipo: tipo, Estado: texto, Fecha: i18n.Fecha(ctx, time.Unix(creada, 0))}
	switch estado {
	case "rechazada":
		v.Motivo = motivo
	case "fallida":
		if admin {
			v.Detalle = motivo
		}
	case "disponible":
		v.TituloID = tituloID
	}
	return v
}
