package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// baseHasta009 crea una base con las migraciones previas a la 010, inserta dos títulos,
// dos filas en mi_lista (con alta 11 y 22) y, si conPerfil1, el perfil 1 (más un perfil 2 siempre).
// Devuelve la ruta; la 010 se aplica al abrir con Abrir.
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
			t.Fatalf("migración %s: %v", f.Name(), err)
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

// CA-1 (a): con perfil 1 las filas previas pasan a él, con sus títulos y fechas; y las restricciones de la nueva tabla.
func TestAceptacionMigracion010ConPerfil1(t *testing.T) {
	s, err := Abrir(baseHasta009(t, true))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cerrar()

	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista`); n != 2 {
		t.Fatalf("mi_lista tiene %d filas, quería 2", n)
	}
	for title, alta := range map[int]int{1: 11, 2: 22} {
		if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista WHERE profile_id = 1 AND title_id = ? AND alta = ?`, title, alta); n != 1 {
			t.Errorf("falta la fila (perfil 1, título %d, alta %d)", title, alta)
		}
	}

	ins := `INSERT INTO mi_lista(profile_id, title_id, alta) VALUES (?, ?, 5)`
	if _, err := s.db.Exec(ins, 1, 1); err == nil {
		t.Error("insertar dos veces (perfil, título) debía fallar por clave primaria")
	}
	if _, err := s.db.Exec(ins, 99, 1); err == nil {
		t.Error("insertar un perfil inexistente debía fallar por clave foránea")
	}
	if _, err := s.db.Exec(ins, 2, 1); err != nil {
		t.Errorf("el mismo título en otro perfil debía aceptarse: %v", err)
	}
	if _, err := s.db.Exec(`DELETE FROM profile WHERE id = 2`); err != nil {
		t.Fatal(err)
	}
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista WHERE profile_id = 2`); n != 0 {
		t.Errorf("el borrado del perfil dejó %d filas suyas", n)
	}
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista WHERE profile_id = 1`); n != 2 {
		t.Errorf("el borrado del perfil 2 dejó %d filas del perfil 1, quería 2", n)
	}
}

// Sin ningún perfil (la versión anterior solo creaba el perfil 1 al guardar progreso), las filas
// de mi_lista se conservan y, al sembrar la cuenta admin, quedan en su perfil.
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
		t.Errorf("hay %d perfiles, quería 1 (el adoptado por admin)", n)
	}
	for title, alta := range map[int]int{1: 11, 2: 22} {
		if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM mi_lista l JOIN profile p ON p.id = l.profile_id
			WHERE p.cuenta_id = ? AND l.title_id = ? AND l.alta = ?`, admin, title, alta); n != 1 {
			t.Errorf("falta la fila (título %d, alta %d) en el perfil de admin", title, alta)
		}
	}
}

// Sin filas en mi_lista, la 010 no crea ningún perfil.
func TestAceptacionMigracion010SinFilasNoCreaPerfil(t *testing.T) {
	s := abrirTemp(t)
	if n := cuentaFilas(t, s, `SELECT COUNT(*) FROM profile`); n != 0 {
		t.Errorf("hay %d perfiles en una base nueva, quería 0", n)
	}
}

// CA-2: las cuatro funciones reciben el perfil y no mezclan listas entre perfiles.
func TestAceptacionListaAislaPerfiles(t *testing.T) {
	s, tit, _ := entornoProgresoPerfil(t)
	a := perfilDeNuevaCuenta(t, s, "ana")
	b := perfilDeNuevaCuenta(t, s, "beto")

	if en, err := s.AlternarLista(a, tit); err != nil || !en {
		t.Fatalf("AlternarLista(A) = %v %v, quería true", en, err)
	}
	if en, err := s.EnLista(a, tit); err != nil || !en {
		t.Errorf("EnLista(A) = %v %v", en, err)
	}
	if en, err := s.EnLista(b, tit); err != nil || en {
		t.Errorf("EnLista(B) = %v %v, quería false", en, err)
	}
	if ids, err := s.IDsLista(a); err != nil || len(ids) != 1 || ids[0] != tit {
		t.Errorf("IDsLista(A) = %v %v", ids, err)
	}
	if ids, err := s.IDsLista(b); err != nil || len(ids) != 0 {
		t.Errorf("IDsLista(B) = %v %v", ids, err)
	}
	if en, err := s.AlternarLista(a, tit); err != nil || en {
		t.Fatalf("segundo AlternarLista(A) = %v %v, quería false", en, err)
	}
	if err := s.FijarLista(a, tit, true); err != nil {
		t.Fatal(err)
	}
	if en, _ := s.EnLista(a, tit); !en {
		t.Error("FijarLista(A, true) debía dejarlo en la lista")
	}
	if en, _ := s.EnLista(b, tit); en {
		t.Error("FijarLista(A) no debe afectar a B")
	}
	if err := s.FijarLista(a, tit, false); err != nil {
		t.Fatal(err)
	}
	if en, _ := s.EnLista(a, tit); en {
		t.Error("FijarLista(A, false) debía quitarlo")
	}
}
