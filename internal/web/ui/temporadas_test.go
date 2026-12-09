package ui

import (
	"context"
	"testing"
)

// Edge cases: input order is preserved and 0 can appear at any position.
func TestTextoTemporadasOrdenYEspeciales(t *testing.T) {
	casos := []struct {
		nombre     string
		temporadas []int
		want       string
	}{
		{"orden de entrada", []int{3, 1}, "Seasons 3, 1"},
		{"especiales al final", []int{2, 0}, "Seasons 2 and specials"},
		{"especiales en medio", []int{1, 0, 3}, "Seasons 1, 3 and specials"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := TextoTemporadas(context.Background(), "show", c.temporadas); got != c.want {
				t.Errorf("TextoTemporadas(show, %v) = %q, want %q", c.temporadas, got, c.want)
			}
		})
	}
}
