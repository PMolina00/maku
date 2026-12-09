package ui

import (
	"context"
	"testing"

	"github.com/PMolina00/maku/internal/meta"
)

func TestTextoDuracionYTemporadas(t *testing.T) {
	for min, quiere := range map[int]string{136: "Runtime: 2 h 16 min", 45: "Runtime: 45 min", 0: ""} {
		if got := TextoDuracion(context.Background(), min); got != quiere {
			t.Errorf("TextoDuracion(%d) = %q, want %q", min, got, quiere)
		}
	}
	casos := []struct {
		numeros []int
		quiere  string
	}{
		{[]int{0}, "0 seasons"},
		{[]int{1}, "1 season"},
		{[]int{0, 1}, "1 season"},
		{[]int{0, 1, 2}, "2 seasons"},
	}
	for _, c := range casos {
		var ts []meta.TemporadaFicha
		for _, n := range c.numeros {
			ts = append(ts, meta.TemporadaFicha{Numero: n})
		}
		if got := TextoTemporadasFicha(context.Background(), ts); got != c.quiere {
			t.Errorf("TextoTemporadasFicha(%v) = %q, want %q", c.numeros, got, c.quiere)
		}
	}
}
