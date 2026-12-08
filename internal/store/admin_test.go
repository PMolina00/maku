package store

import (
	"testing"
	"time"
)

func TestResumenAdmin(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movie", Root: "/r"}))
	a := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "A", Year: 2000}))
	b := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "B", Year: 2001}))
	c := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "C", Year: 2002}))
	serie := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "show", Name: "S"}))
	ok(s.AsegurarTitleSinClasificar(lib, "x.mkv", ""))
	fa := ok(s.InsertarFile(File{TitleID: a, Path: "/r/a.mkv", Size: 100, Duration: 60}))
	ok(s.InsertarFile(File{TitleID: b, Path: "/r/b.mkv", Size: 50, Duration: 30}))
	ok(s.InsertarStream(Stream{FileID: fa, Idx: 2, Type: "s", Codec: "subrip"}))
	temp := ok(s.InsertarSeason(Season{TitleID: serie, Number: 1}))
	ep := ok(s.InsertarEpisode(Episode{SeasonID: temp, Number: 1}))
	ok(s.InsertarFile(File{EpisodeID: ep, Path: "/r/e.mkv", Size: 10, Duration: 10}))
	if _, err := s.db.Exec(`UPDATE file SET prepared_at=1 WHERE id=?`, fa); err != nil {
		t.Fatal(err)
	}
	r, err := s.ResumenBiblioteca()
	want := ResumenBiblioteca{Peliculas: 3, Series: 1, SinClasificar: 1, Temporadas: 1, Episodios: 1, Archivos: 3, Preparados: 1, ConSubs: 1, Duracion: 100, Bytes: 160}
	if err != nil || r != want {
		t.Fatalf("biblioteca = %+v, %v; quiero %+v", r, err, want)
	}

	if err := s.GuardarMeta(Meta{TitleID: a, TmdbID: 1}, time.Now()); err != nil {
		t.Fatal(err)
	}
	s.MarcarImagenes(a)
	s.MarcarNoEncontrado(c, time.Now())
	m, err := s.ResumenMeta()
	if err != nil || m.Identificados != 1 || m.ConImagenes != 1 || m.Pendientes != 2 || len(m.NoEncontrados) != 1 || m.NoEncontrados[0].Name != "C" || m.NoEncontrados[0].Year != 2002 {
		t.Fatalf("meta = %+v, %v", m, err)
	}
}
