package ui

import (
	"strings"
	"time"
)

// SolicitudVista es una fila de la pantalla Mis solicitudes.
type SolicitudVista struct {
	Titulo, Tipo, Estado, Fecha string
	Anio                        int
	Motivo, Detalle             string // motivo de rechazo y detalle técnico (solo administradores)
	TituloID                    int64  // id de la ficha; 0 si no hay enlace
	ID                          int64  // id de la solicitud
	Reintentar                  bool   // muestra el botón Reintentar (fallida propia)
	Temporadas                  string // texto de temporadas de una serie; vacío si no aplica
}

var estadosSolicitud = map[string]string{
	"pendiente":  "Pendiente",
	"enviada":    "Enviada",
	"disponible": "Disponible",
	"rechazada":  "Rechazada",
	"fallida":    "Fallida",
}

// claseEstadoSolicitud devuelve el modificador CSS del estado (clave interna o texto en español); vacío si no se reconoce.
func claseEstadoSolicitud(estado string) string {
	clave := strings.ToLower(strings.TrimSpace(estado))
	if _, ok := estadosSolicitud[clave]; !ok {
		return ""
	}
	return "mk-estado-" + clave
}

// NuevaSolicitudVista arma la fila con el estado en español, el tipo legible y la fecha (creada en segundos Unix).
// El motivo de una rechazada o el detalle de una fallida (solo si admin) llegan en motivo; tituloID es la ficha de una disponible (0 si no se resolvió).
func NuevaSolicitudVista(titulo string, anio int, kind, estado, motivo string, creada, tituloID int64, admin bool) SolicitudVista {
	tipo := "Serie"
	if kind == "movie" {
		tipo = "Película"
	}
	texto, ok := estadosSolicitud[estado]
	if !ok {
		texto = estado
	}
	v := SolicitudVista{Titulo: titulo, Anio: anio, Tipo: tipo, Estado: texto, Fecha: time.Unix(creada, 0).Format("02/01/2006")}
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
