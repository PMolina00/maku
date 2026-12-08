package store

import (
	"testing"
	"time"
)

func TestMetaGuardarLeerYPendientes(t *testing.T) {
	s := abrirTemp(t)
	if err := s.Migrar(); err != nil { // migrar dos veces no falla
		t.Fatal(err)
	}
	lib := ok(s.InsertarLibrary(Library{Kind: "movie", Root: "/r"}))
	nuevo := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "A", Year: 2000}))
	ident := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "B", Year: 2001}))
	noenc := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "C", Year: 2002}))
	viejo := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "D", Year: 2003}))
	sinclas := ok(s.AsegurarTitleSinClasificar(lib, "x.mkv", ""))
	ahora := time.Now()

	m := Meta{TitleID: ident, TmdbID: 7, Titulo: "Be", Original: "Bee", Descripcion: "desc", Generos: "Drama, Cine",
		Nota: 7.5, Anio: 2001, Minutos: 99, PosterPath: "/p.jpg", FondoPath: "/f.jpg"}
	if err := s.GuardarMeta(m, ahora); err != nil {
		t.Fatal(err)
	}
	if err := s.MarcarImagenes(ident); err != nil {
		t.Fatal(err)
	}
	s.MarcarNoEncontrado(noenc, ahora)
	s.MarcarNoEncontrado(viejo, ahora.Add(-8*24*time.Hour))

	got, err := s.LeerMeta(ident)
	if err != nil {
		t.Fatal(err)
	}
	if got.Estado != MetaIdentificado || got.TmdbID != 7 || got.Titulo != "Be" || got.Descripcion != "desc" ||
		got.Nota != 7.5 || got.Minutos != 99 || got.FondoPath != "/f.jpg" || !got.ImagenesListas {
		t.Fatalf("metadatos leídos incorrectos: %+v", got)
	}
	pend, err := s.TitulosPendientes(ahora)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[int64]bool{}
	for _, p := range pend {
		ids[p.ID] = true
	}
	if len(ids) != 2 || !ids[nuevo] || !ids[viejo] || ids[sinclas] {
		t.Fatalf("pendientes = %v, quería {nuevo, viejo}", ids)
	}
}
