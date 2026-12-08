package ui

import "testing"

func TestURLImagenTMDBSinBarraInicial(t *testing.T) {
	casos := []struct{ tam, ruta, quiere string }{
		{"w185", "abc.jpg", "/solicitar/img/w185/abc.jpg"},
		{"w500", "/p_1-2.png", "/solicitar/img/w500/p_1-2.png"},
	}
	for _, c := range casos {
		if got := URLImagenTMDB(c.tam, c.ruta); got != c.quiere {
			t.Errorf("URLImagenTMDB(%q, %q) = %q, se esperaba %q", c.tam, c.ruta, got, c.quiere)
		}
	}
}
