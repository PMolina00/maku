package ui

import "testing"

// Each request state (key or Spanish text) gets its own class.
func TestClaseEstadoSolicitud(t *testing.T) {
	casos := []struct{ entrada, esperada string }{
		{"pendiente", "mk-estado-pendiente"},
		{"enviada", "mk-estado-enviada"},
		{"disponible", "mk-estado-disponible"},
		{"rechazada", "mk-estado-rechazada"},
		{"fallida", "mk-estado-fallida"},
		{"Pending", "mk-estado-pendiente"},
		{"Sent", "mk-estado-enviada"},
		{"Available", "mk-estado-disponible"},
		{"Rejected", "mk-estado-rechazada"},
		{"FAILED", "mk-estado-fallida"},
		{"", ""},
		{"otra cosa", ""},
	}
	for _, c := range casos {
		if got := claseEstadoSolicitud(c.entrada); got != c.esperada {
			t.Errorf("claseEstadoSolicitud(%q) = %q, want %q", c.entrada, got, c.esperada)
		}
	}
}
