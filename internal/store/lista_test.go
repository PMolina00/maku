package store

import (
	"reflect"
	"testing"
)

// My list errors and ordering not covered by the acceptance tests.
func TestListaPerfilInexistenteYOrden(t *testing.T) {
	s, tit, _ := entornoProgresoPerfil(t)
	a := perfilDeNuevaCuenta(t, s, "ana")
	if err := s.FijarLista(99999, tit, true); err == nil {
		t.Error("adding with a missing profile should fail")
	}
	otro := ok(s.InsertarTitle(Title{LibraryID: ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/x"})), Kind: "movie", Name: "Otro"}))
	for _, id := range []int64{tit, otro} {
		if err := s.FijarLista(a, id, true); err != nil {
			t.Fatal(err)
		}
	}
	if ids, err := s.IDsLista(a); err != nil || !reflect.DeepEqual(ids, []int64{otro, tit}) {
		t.Errorf("IDsLista = %v, %v; want most recent first", ids, err)
	}
}
