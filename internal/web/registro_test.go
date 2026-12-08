package web

import (
	"net/http"
	"testing"
)

// Las funciones se invocan en el orden en que se registraron.
func TestRegistrarRutasConservaOrden(t *testing.T) {
	previa := rutasRegistradas
	t.Cleanup(func() { rutasRegistradas = previa })
	rutasRegistradas = nil

	var orden []int
	for i := 1; i <= 3; i++ {
		registrarRutas(func(*http.ServeMux, Deps) { orden = append(orden, i) })
	}
	mux := http.NewServeMux()
	for _, f := range rutasRegistradas {
		f(mux, Deps{})
	}
	if len(orden) != 3 || orden[0] != 1 || orden[1] != 2 || orden[2] != 3 {
		t.Errorf("orden = %v, quería [1 2 3]", orden)
	}
}
