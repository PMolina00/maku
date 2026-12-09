package ui

import "testing"

func TestClaseEstadoSolicitudLimites(t *testing.T) {
	casos := []struct{ entrada, esperada string }{
		{"  Sent ", "mk-estado-enviada"},
		{"AVAILABLE", "mk-estado-disponible"},
		{"rechazada", "mk-estado-rechazada"},
		{"mk-estado-fallida", ""},
		{"   ", ""},
	}
	for _, c := range casos {
		if got := claseEstadoSolicitud(c.entrada); got != c.esperada {
			t.Errorf("claseEstadoSolicitud(%q) = %q, want %q", c.entrada, got, c.esperada)
		}
	}
}
