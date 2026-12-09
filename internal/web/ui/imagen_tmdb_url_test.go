package ui

import (
	"strings"
	"testing"
)

// URLImagenTMDB builds local URLs and never points to tmdb.org.
func TestURLImagenTMDBLocal(t *testing.T) {
	casos := []struct{ tam, ruta, quiere string }{
		{"w342", "/abc.jpg", "/solicitar/img/w342/abc.jpg"},
		{"w342", "", ""},
		{"w780", "/fondo.png", "/solicitar/img/w780/fondo.png"},
	}
	for _, c := range casos {
		got := URLImagenTMDB(c.tam, c.ruta)
		if got != c.quiere {
			t.Errorf("URLImagenTMDB(%q, %q) = %q, expected %q", c.tam, c.ruta, got, c.quiere)
		}
		if strings.Contains(got, "tmdb.org") {
			t.Errorf("URL %q contains tmdb.org", got)
		}
	}
}
