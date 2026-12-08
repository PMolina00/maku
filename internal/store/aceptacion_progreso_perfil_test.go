package store

import (
	"path/filepath"
	"testing"
)

// entornoProgresoPerfil abre un store temporal con un archivo y devuelve su id.
func entornoProgresoPerfil(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	s, err := Abrir(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Cerrar() })
	lib, err := s.InsertarLibrary(Library{Kind: "movie", Root: "/m"})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "Peli"})
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.InsertarFile(File{TitleID: tit, Path: "/m/a.mkv", Duration: 7440})
	if err != nil {
		t.Fatal(err)
	}
	return s, tit, f
}

// perfilDeNuevaCuenta crea una cuenta y devuelve el id de su primer perfil.
func perfilDeNuevaCuenta(t *testing.T, s *Store, usuario string) int64 {
	t.Helper()
	id, err := s.CrearCuenta(Cuenta{Usuario: usuario, Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := s.PerfilesDe(id)
	if err != nil || len(ps) == 0 {
		t.Fatalf("perfiles de %s: %v, %v", usuario, ps, err)
	}
	return ps[0].ID
}

// CA-1: las cuatro funciones reciben el perfil como primer parámetro y no mezclan perfiles.
func TestAceptacionProgresoAislaPerfiles(t *testing.T) {
	s, tit, f := entornoProgresoPerfil(t)
	a := perfilDeNuevaCuenta(t, s, "ana")
	b := perfilDeNuevaCuenta(t, s, "beto")

	if err := s.GuardarProgreso(a, f, 120, 7440); err != nil {
		t.Fatal(err)
	}
	if pos, visto, ok, err := s.ProgresoDe(a, f); err != nil || !ok || visto || pos != 120 {
		t.Errorf("ProgresoDe(A) = %v %v %v %v", pos, visto, ok, err)
	}
	if _, _, ok, err := s.ProgresoDe(b, f); err != nil || ok {
		t.Errorf("ProgresoDe(B) debía estar vacío: %v %v", ok, err)
	}
	if cs, err := s.ContinuarViendo(a, 10); err != nil || len(cs) != 1 || cs[0].FileID != f {
		t.Errorf("ContinuarViendo(A) = %v %v", cs, err)
	}
	if cs, err := s.ContinuarViendo(b, 10); err != nil || len(cs) != 0 {
		t.Errorf("ContinuarViendo(B) = %v %v", cs, err)
	}
	if m, err := s.ProgresosDeTitle(a, tit); err != nil || m[f].Posicion != 120 {
		t.Errorf("ProgresosDeTitle(A) = %v %v", m, err)
	}
	if m, err := s.ProgresosDeTitle(b, tit); err != nil || len(m) != 0 {
		t.Errorf("ProgresosDeTitle(B) = %v %v", m, err)
	}
}

// CA-4: el progreso previo del perfil 1 sigue visible con el perfil de admin y no se crea un perfil "Principal".
func TestAceptacionProgresoPrevioDelPerfil1(t *testing.T) {
	s, tit, f := entornoProgresoPerfil(t)
	for _, q := range []string{
		`INSERT INTO profile(id, name) VALUES (1, 'Principal')`,
		`INSERT INTO progress(profile_id, file_id, position, duration, watched, updated_at) VALUES (1, ` + itoaProgreso(f) + `, 20, 100, 0, 1)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	admin, err := s.CrearCuenta(Cuenta{Usuario: "admin", Hash: "x", Rol: "admin", Administrar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := s.PerfilesDe(admin)
	if err != nil || len(ps) == 0 || ps[0].ID != 1 {
		t.Fatalf("el primer perfil de admin debía ser el 1: %v %v", ps, err)
	}
	if cs, err := s.ContinuarViendo(ps[0].ID, 10); err != nil || len(cs) != 1 || cs[0].FileID != f {
		t.Errorf("ContinuarViendo = %v %v", cs, err)
	}
	if m, err := s.ProgresosDeTitle(ps[0].ID, tit); err != nil || m[f].Posicion != 20 {
		t.Errorf("ProgresosDeTitle = %v %v", m, err)
	}
	otro := perfilDeNuevaCuenta(t, s, "ana")
	if err := s.GuardarProgreso(otro, f, 50, 7440); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM profile WHERE name = 'Principal'`).Scan(&n); err != nil || n != 0 {
		t.Errorf("perfiles 'Principal' = %d (%v); quería 0", n, err)
	}
}

func itoaProgreso(n int64) string {
	return string(appendInt(nil, n))
}

func appendInt(b []byte, n int64) []byte {
	if n >= 10 {
		b = appendInt(b, n/10)
	}
	return append(b, byte('0'+n%10))
}
