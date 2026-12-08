package ui

import "testing"

// CA-1: TextoTemporadas formatea las temporadas según el tipo.
func TestAceptacionTextoTemporadas(t *testing.T) {
	casos := []struct {
		nombre     string
		kind       string
		temporadas []int
		want       string
	}{
		{"película con lista", "movie", []int{1, 2}, ""},
		{"serie lista vacía", "show", []int{}, "Serie completa"},
		{"serie nil", "show", nil, "Serie completa"},
		{"una temporada", "show", []int{1}, "Temporada 1"},
		{"varias temporadas", "show", []int{1, 2}, "Temporadas 1, 2"},
		{"solo especiales", "show", []int{0}, "Especiales"},
		{"temporadas y especiales", "show", []int{0, 1, 2}, "Temporadas 1, 2 y especiales"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := TextoTemporadas(c.kind, c.temporadas); got != c.want {
				t.Errorf("TextoTemporadas(%q, %v) = %q, quería %q", c.kind, c.temporadas, got, c.want)
			}
		})
	}
}
