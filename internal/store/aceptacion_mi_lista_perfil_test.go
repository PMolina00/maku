package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// baseHasta009 creates a database with the migrations before 010, inserts two titles,
// two mi_lista rows (with alta 11 and 22) and, if conPerfil1, profile 1 (plus a profile 2 always).
// It returns the path; 010 is applied when opening with Abrir.
func baseHasta009(t *testing.T, conPerfil1 bool) string {
	t.Helper()
	ruta := filepath.Join(t.TempDir(), "maku.db")
	db, err := sql.Open("sqlite", "file:"+ruta+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TABLE schema_migrations (nombre TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	ficheros, err := migraciones.ReadDir("migraciones")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ficheros {
		if f.Name() >= "010" {
			continue
		}
		txt, err := migraciones.ReadFile("migraciones/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(txt)); err != nil {
			t.Fatalf("migration %s: %v", f.Name(), err)
		}
		if _, err := db.Exec(`INSERT INTO schema_migrations(nombre) VALUES (?)`, f.Name()); err != nil {
			t.Fatal(err)
		}
	}
	qs := []string{
		`INSERT INTO library(id, kind, root) VALUES (1, 'movies', '/m')`,
		`INSERT INTO title(id, library_id, kind, name) VALUES (1, 1, 'movie', 'Uno')`,
		`INSERT INTO title(id, library_id, kind, name) VALUES (2, 1, 'movie', 'Dos')`,
		`INSERT INTO profile(id, name) VALUES (2, 'Otro')`,
		`INSERT INTO mi_lista(title_id, alta) VALUES (1, 11)`,
		`INSERT INTO mi_lista(title_id, alta) VALUES (2, 22)`,
	}
	if conPerfil1 {
		qs = append([]string{`INSERT INTO profile(id, name) VALUES (1, 'Principal')`}, qs...)
	}
	for _, q := range qs {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	return ruta
}

func cuentaFilas(t *testing.T, s *Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// With profile 1, existing rows move to it with their titles and dates; also checks the new table's constraints.
func TestAceptacionMigracion010ConPerfil1(t *testing.T) {
	s, err := Abrir(baseHasta009(t, true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cerrar()

	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista`); n != 2 {
		t.Fatalf("mi_lista has %d rows, want 2", n)
	}
	for title, alta := range map[int]int{1: 11, 2: 22} {
		if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista WHERE profile_id = 1 AND title_id = ? AND alta = ?`, title, alta); n != 1 {
			t.Errorf("missing row (profile 1, title %d, alta %d)", title, alta)
		}
	}

	ins := `INSERT INTO mi_lista(profile_id, title_id, alta) VALUES (?, ?, 5)`
	if _, err := s.db.Exec(ins, 1, 1); err == nil {
		t.Error("inserting (profile, title) twice should fail on the primary key")
	}
	if _, err := s.db.Exec(ins, 99, 1); err == nil {
		t.Error("inserting a missing profile should fail on the foreign key")
	}
	if _, err := s.db.Exec(ins, 2, 1); err != nil {
		t.Errorf("the same title in another profile should be accepted: %v", err)
	}
	if _, err := s.db.Exec(`DELETE FROM profile WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista WHERE profile_id = 2`); n != 0 {
		t.Errorf("deleting the profile left %d of its rows", n)
	}
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista WHERE profile_id = 1`); n != 2 {
		t.Errorf("deleting profile 2 left %d rows of profile 1, want 2", n)
	}
}

// With no profile at all, the mi_lista rows are kept and, once the admin account is seeded,
// end up in its profile.
func TestAceptacionMigracion010SinPerfiles(t *testing.T) {
	ruta := baseHasta009(t, false)
	db, err := sql.Open("sqlite", "file:"+ruta+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM profile`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	s, err := Abrir(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cerrar()
	admin, err := s.CrearCuenta(Cuenta{Usuario: "admin", Hash: "x", Rol: "admin", Administrar: true, Solicitar: true, AutoAprobar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM profile`); n != 1 {
		t.Errorf("%d profiles, want 1 (the one adopted by admin)", n)
	}
	for title, alta := range map[int]int{1: 11, 2: 22} {
		if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista l JOIN profile p ON p.id = l.profile_id
			WHERE p.cuenta_id = ? AND l.title_id = ? AND l.alta = ?`, admin, title, alta); n != 1 {
			t.Errorf("missing row (title %d, alta %d) in the admin profile", title, alta)
		}
	}
}

// With no mi_lista rows, 010 creates no profile.
func TestAceptacionMigracion010SinFilasNoCreaPerfil(t *testing.T) {
	s := abrirTemp(t)
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM profile`); n != 0 {
		t.Errorf("%d profiles in a new database, want 0", n)
	}
}

// The four functions take the profile and do not mix lists across profiles.
func TestAceptacionListaAislaPerfiles(t *testing.T) {
	s, tit, _ := entornoProgresoPerfil(t)
	a := perfilDeNuevaCuenta(t, s, "ana")
	b := perfilDeNuevaCuenta(t, s, "beto")

	if en, err := s.AlternarLista(a, tit); err != nil || !en {
		t.Fatalf("AlternarLista(A) = %v %v, want true", en, err)
	}
	if en, err := s.EnLista(a, tit); err != nil || !en {
		t.Errorf("EnLista(A) = %v %v", en, err)
	}
	if en, err := s.EnLista(b, tit); err != nil || en {
		t.Errorf("EnLista(B) = %v %v, want false", en, err)
	}
	if ids, err := s.IDsLista(a); err != nil || len(ids) != 1 || ids[0] != tit {
		t.Errorf("IDsLista(A) = %v %v", ids, err)
	}
	if ids, err := s.IDsLista(b); err != nil || len(ids) != 0 {
		t.Errorf("IDsLista(B) = %v %v", ids, err)
	}
	if en, err := s.AlternarLista(a, tit); err != nil || en {
		t.Fatalf("second AlternarLista(A) = %v %v, want false", en, err)
	}
	if err := s.FijarLista(a, tit, true); err != nil {
		t.Fatal(err)
	}
	if en, _ := s.EnLista(a, tit); !en {
		t.Error("FijarLista(A, true) should leave it in the list")
	}
	if en, _ := s.EnLista(b, tit); en {
		t.Error("FijarLista(A) must not affect B")
	}
	if err := s.FijarLista(a, tit, false); err != nil {
		t.Fatal(err)
	}
	if en, _ := s.EnLista(a, tit); en {
		t.Error("FijarLista(A, false) should remove it")
	}
}
