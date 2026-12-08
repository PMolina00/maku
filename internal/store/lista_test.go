package store

import (
	"reflect"
	"testing"
)

// Errores y orden de Mi lista que la aceptación no cubre.
func TestListaPerfilInexistenteYOrden(t *testing.T) {
	s, tit, _ := entornoProgresoPerfil(t)
	a := perfilDeNuevaCuenta(t, s, "ana")
	if err := s.FijarLista(99999, tit, true); err == nil {
		t.Error("agregar con un perfil inexistente debía fallar")
	}
	otro := ok(s.InsertarTitle(Title{LibraryID: ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/x"})), Kind: "movie", Name: "Otro"}))
	for _, id := range []int64{tit, otro} {
		if err := s.FijarLista(a, id, true); err != nil {
			t.Fatal(err)
		}
	}
	if ids, err := s.IDsLista(a); err != nil || !reflect.DeepEqual(ids, []int64{otro, tit}) {
		t.Errorf("IDsLista = %v, %v; quería el más reciente primero", ids, err)
	}
}
