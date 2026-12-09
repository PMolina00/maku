package ui

import (
	"context"
	"testing"
)

// TextoTemporadas formats seasons according to the kind.
func TestAceptacionTextoTemporadas(t *testing.T) {
	casos := []struct {
		nombre     string
		kind       string
		temporadas []int
		want       string
	}{
		{"película con lista", "movie", []int{1, 2}, ""},
		{"serie lista vacía", "show", []int{}, "Full series"},
		{"serie nil", "show", nil, "Full series"},
		{"una temporada", "show", []int{1}, "Season 1"},
		{"varias temporadas", "show", []int{1, 2}, "Seasons 1, 2"},
		{"solo especiales", "show", []int{0}, "Specials"},
		{"temporadas y especiales", "show", []int{0, 1, 2}, "Seasons 1, 2 and specials"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := TextoTemporadas(context.Background(), c.kind, c.temporadas); got != c.want {
				t.Errorf("TextoTemporadas(%q, %v) = %q, want %q", c.kind, c.temporadas, got, c.want)
			}
		})
	}
}
