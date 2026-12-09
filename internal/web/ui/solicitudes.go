package ui

import (
	"strings"
	"time"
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

// estadosSolicitud maps each stored request status to its display label.
var estadosSolicitud = map[string]string{
	"pendiente":  "Pending",
	"enviada":    "Sent",
	"disponible": "Available",
	"rechazada":  "Rejected",
	"fallida":    "Failed",
}

// EtiquetaEstadoSolicitud returns the display label of a stored status (the status itself if unknown).
func EtiquetaEstadoSolicitud(estado string) string {
	if texto, ok := estadosSolicitud[estado]; ok {
		return texto
	}
	return estado
}

// claseEstadoSolicitud returns the CSS modifier of a status (stored value or display label); empty if unknown.
func claseEstadoSolicitud(estado string) string {
	e := strings.ToLower(strings.TrimSpace(estado))
	for clave, texto := range estadosSolicitud {
		if e == clave || e == strings.ToLower(texto) {
			return "mk-estado-" + clave
		}
	}
	return ""
}

// NuevaSolicitudVista builds the row with the status label, the readable type and the date (creada in Unix seconds).
// motivo carries the reason of a rejected request or the detail of a failed one (admins only); tituloID is the details page of an available one (0 if unresolved).
func NuevaSolicitudVista(titulo string, anio int, kind, estado, motivo string, creada, tituloID int64, admin bool) SolicitudVista {
	tipo := "Series"
	if kind == "movie" {
		tipo = "Movie"
	}
	texto, ok := estadosSolicitud[estado]
	if !ok {
		texto = estado
	}
	v := SolicitudVista{Titulo: titulo, Anio: anio, Tipo: tipo, Estado: texto, Fecha: time.Unix(creada, 0).Format("2006-01-02")}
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
