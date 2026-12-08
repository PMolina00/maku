package ui

import "testing"

// Casos límite que la aceptación no cubre: se respeta el orden de entrada y 0 puede ir en cualquier posición.
func TestTextoTemporadasOrdenYEspeciales(t *testing.T) {
	casos := []struct {
		nombre     string
		temporadas []int
		want       string
	}{
		{"orden de entrada", []int{3, 1}, "Temporadas 3, 1"},
		{"especiales al final", []int{2, 0}, "Temporadas 2 y especiales"},
		{"especiales en medio", []int{1, 0, 3}, "Temporadas 1, 3 y especiales"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if got := TextoTemporadas("show", c.temporadas); got != c.want {
				t.Errorf("TextoTemporadas(show, %v) = %q, quería %q", c.temporadas, got, c.want)
			}
		})
	}
}
