package ui

import "github.com/a-h/templ"

// SolicitudFila is a request on the Admin → Requests page.
type SolicitudFila struct {
	ID          int64
	Usuario     string
	Titulo      string
	Estado      string
	Motivo      string // failure reason; shown only for failed requests
	Temporadas  string // seasons text of a series; empty if not applicable
	Actualizada string
}

// SolicitudesVista holds the open requests (pending and failed) and the latest resolved ones.
type SolicitudesVista struct {
	Abiertas  []SolicitudFila
	Resueltas []SolicitudFila
}

func accionSolicitud(id int64, accion string) templ.SafeURL {
	return templ.SafeURL("/admin/solicitudes/" + itoa(id) + "/" + accion)
}
