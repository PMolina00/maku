package store

import "testing"

func sembrarProgreso(_ *testing.T, s *Store) (peli, f1, f2, f3 int64) {
	lib := ok(s.InsertarLibrary(Library{Kind: "movie", Root: "/r"}))
	peli = ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "P"}))
	f1 = ok(s.InsertarFile(File{TitleID: peli, Path: "/r/a", Duration: 1000}))
	serie := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "show", Name: "S"}))
	te := ok(s.InsertarSeason(Season{TitleID: serie, Number: 1}))
	e1 := ok(s.InsertarEpisode(Episode{SeasonID: te, Number: 1}))
	e2 := ok(s.InsertarEpisode(Episode{SeasonID: te, Number: 2}))
	f2 = ok(s.InsertarFile(File{EpisodeID: e1, Path: "/r/e1", Duration: 1000}))
	f3 = ok(s.InsertarFile(File{EpisodeID: e2, Path: "/r/e2", Duration: 1000}))
	return
}

// perfilAdmin crea la cuenta admin y devuelve su primer perfil.
func perfilAdmin(s *Store) int64 {
	id := ok(s.CrearCuenta(cuentaDe("admin", "admin", true, true)))
	return ok(s.PerfilesDe(id))[0].ID
}

func TestProgreso(t *testing.T) {
	s := abrirTemp(t)
	p := perfilAdmin(s)
	_, f1, f2, f3 := sembrarProgreso(t, s)
	if _, _, ok, _ := s.ProgresoDe(p, f1); ok {
		t.Fatal("no debería haber progreso")
	}
	if err := s.GuardarProgreso(p, f1, 300, 1000); err != nil {
		t.Fatal(err)
	}
	if pos, v, ok, _ := s.ProgresoDe(p, f1); !ok || v || pos != 300 {
		t.Errorf("leído %v %v %v", pos, v, ok)
	}
	// Visto al 90 % y por quedar menos de 60 s.
	_ = s.GuardarProgreso(p, f2, 900, 1000)
	_ = s.GuardarProgreso(p, f3, 950, 1040)
	for _, f := range []int64{f2, f3} {
		if _, v, _, _ := s.ProgresoDe(p, f); !v {
			t.Errorf("file %d debería estar visto", f)
		}
	}
	// Continuar viendo: excluye vistos; orden por reciente.
	_ = s.GuardarProgreso(p, f2, 100, 1000)
	cs, err := s.ContinuarViendo(p, 10)
	if err != nil || len(cs) != 2 || cs[0].FileID != f2 || cs[0].Titulo != "S" || cs[0].Episodio != 1 || cs[1].FileID != f1 {
		t.Fatalf("continuar: %+v %v", cs, err)
	}
	_ = s.GuardarProgreso(p, f1, 990, 1000)
	if cs, _ := s.ContinuarViendo(p, 10); len(cs) != 1 {
		t.Errorf("los vistos no deben salir: %+v", cs)
	}
	if sig, ok, _ := s.SiguienteArchivo(f2); !ok || sig != f3 {
		t.Errorf("siguiente de f2: %d %v", sig, ok)
	}
	if _, ok, _ := s.SiguienteArchivo(f3); ok {
		t.Error("el último no tiene siguiente")
	}
	// Cascada.
	if err := s.BorrarFile(f2); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := s.ProgresoDe(p, f2); ok {
		t.Error("el progreso debe borrarse con el file")
	}
}
