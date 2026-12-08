package ui

import "testing"

// CA-3: cada estado de solicitud (clave o texto en español) da su propia clase.
func TestAceptacionClaseEstadoSolicitud(t *testing.T) {
	casos := []struct{ entrada, esperada string }{
		{"pendiente", "mk-estado-pendiente"},
		{"enviada", "mk-estado-enviada"},
		{"disponible", "mk-estado-disponible"},
		{"rechazada", "mk-estado-rechazada"},
		{"fallida", "mk-estado-fallida"},
		{"Pendiente", "mk-estado-pendiente"},
		{"Enviada", "mk-estado-enviada"},
		{"Disponible", "mk-estado-disponible"},
		{"Rechazada", "mk-estado-rechazada"},
		{"FALLIDA", "mk-estado-fallida"},
		{"", ""},
		{"otra cosa", ""},
	}
	for _, c := range casos {
		if got := claseEstadoSolicitud(c.entrada); got != c.esperada {
			t.Errorf("claseEstadoSolicitud(%q) = %q, quiero %q", c.entrada, got, c.esperada)
		}
	}
}
