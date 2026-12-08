package web

import (
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

// masRecientes ordena por 'actualizada' descendente y desempata por id descendente.
func TestMasRecientesDesempataPorID(t *testing.T) {
	l := []store.Solicitud{{ID: 1, Actualizada: 10}, {ID: 2, Actualizada: 30}, {ID: 3, Actualizada: 10}, {ID: 4, Actualizada: 20}}
	masRecientes(l)
	want := []int64{2, 4, 3, 1}
	for i, s := range l {
		if s.ID != want[i] {
			t.Fatalf("posición %d: id %d, quería %d", i, s.ID, want[i])
		}
	}
}
