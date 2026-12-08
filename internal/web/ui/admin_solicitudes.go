package ui

import "github.com/a-h/templ"

// SolicitudFila es una solicitud en la pantalla Admin → Solicitudes.
type SolicitudFila struct {
	ID          int64
	Usuario     string
	Titulo      string
	Estado      string
	Motivo      string // motivo del fallo; solo se muestra en las fallidas
	Temporadas  string // texto de temporadas de una serie; vacío si no aplica
	Actualizada string
}

// SolicitudesVista son las abiertas (pendientes y fallidas) y las últimas resueltas.
type SolicitudesVista struct {
	Abiertas  []SolicitudFila
	Resueltas []SolicitudFila
}

func accionSolicitud(id int64, accion string) templ.SafeURL {
	return templ.SafeURL("/admin/solicitudes/" + itoa(id) + "/" + accion)
}
