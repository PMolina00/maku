package store

import (
	"testing"
	"time"
)

func TestTitulosLista(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movie", Root: "/r"}))
	peli := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "akira", Year: 1988}))
	ok(s.InsertarFile(File{TitleID: peli, Path: "/r/a.mkv", Mtime: 100}))
	ok(s.InsertarFile(File{TitleID: peli, Path: "/r/b.mkv", Mtime: 300}))
	serie := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "show", Name: "lain"}))
	ep := ok(s.InsertarEpisode(Episode{SeasonID: ok(s.InsertarSeason(Season{TitleID: serie, Number: 1})), Number: 1}))
	ok(s.InsertarFile(File{EpisodeID: ep, Path: "/r/e.mkv", Mtime: 200}))
	if err := s.GuardarMeta(Meta{TitleID: peli, Titulo: "Akira ES", Generos: "Animación, Ciencia ficción", Nota: 8.1, Anio: 1988}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := s.MarcarImagenes(peli); err != nil {
		t.Fatal(err)
	}
	ls, err := s.TitulosLista()
	if err != nil || len(ls) != 2 {
		t.Fatalf("lista: %v %v", ls, err)
	}
	a, l := ls[0], ls[1]
	if a.Nombre != "Akira ES" || a.Base != "akira" || !a.Poster || a.Nota != 8.1 || a.Generos != "Animación, Ciencia ficción" || a.Alta != 300 {
		t.Errorf("película: %+v", a)
	}
	if l.Nombre != "lain" || l.Poster || l.Alta != 200 {
		t.Errorf("serie: %+v", l)
	}
}
