package ui

import "testing"

func TestClaseEstadoSolicitudLimites(t *testing.T) {
	casos := []struct{ entrada, esperada string }{
		{"  Enviada ", "mk-estado-enviada"},
		{"DISPONIBLE", "mk-estado-disponible"},
		{"rechazada", "mk-estado-rechazada"},
		{"mk-estado-fallida", ""},
		{"   ", ""},
	}
	for _, c := range casos {
		if got := claseEstadoSolicitud(c.entrada); got != c.esperada {
			t.Errorf("claseEstadoSolicitud(%q) = %q, quiero %q", c.entrada, got, c.esperada)
		}
	}
}
