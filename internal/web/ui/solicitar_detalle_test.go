package ui

import (
	"testing"

	"github.com/PMolina00/maku/internal/meta"
)

func TestTextoDuracionYTemporadas(t *testing.T) {
	for min, quiere := range map[int]string{136: "Duración: 2 h 16 min", 45: "Duración: 45 min", 0: ""} {
		if got := TextoDuracion(min); got != quiere {
			t.Errorf("TextoDuracion(%d) = %q, quería %q", min, got, quiere)
		}
	}
	casos := []struct {
		numeros []int
		quiere  string
	}{
		{[]int{0}, "0 temporadas"},
		{[]int{1}, "1 temporada"},
		{[]int{0, 1}, "1 temporada"},
		{[]int{0, 1, 2}, "2 temporadas"},
	}
	for _, c := range casos {
		var ts []meta.TemporadaFicha
		for _, n := range c.numeros {
			ts = append(ts, meta.TemporadaFicha{Numero: n})
		}
		if got := TextoTemporadasFicha(ts); got != c.quiere {
			t.Errorf("TextoTemporadasFicha(%v) = %q, quería %q", c.numeros, got, c.quiere)
		}
	}
}
