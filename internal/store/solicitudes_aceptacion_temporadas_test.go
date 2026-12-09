package store

import (
	"database/sql"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// Helpers for the season acceptance tests.

func aceptTempSol(cuenta int64, kind string, tmdb int64, temporadas []int) Solicitud {
	x := aceptacionSol(cuenta, kind, tmdb, "T")
	x.Temporadas = temporadas
	return x
}

// aceptTempTitulo creates a show with the given tmdb_id and metadata state; it returns its id.
func aceptTempTitulo(t *testing.T, s *Store, nombre string, tmdb int64, estado int) int64 {
	t.Helper()
	lib := ok(s.InsertarLibrary(Library{Kind: "shows", Root: "/s/" + nombre}))
	id := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "show", Name: nombre, Year: 2020}))
	if _, err := s.db.Exec(`UPDATE title SET meta_estado=?, tmdb_id=? WHERE id=?`, estado, tmdb, id); err != nil {
		t.Fatal(err)
	}
	return id
}

// aceptTempTemporada creates the season with one episode; with a file if conArchivo.
func aceptTempTemporada(t *testing.T, s *Store, titleID int64, num int, conArchivo bool) {
	t.Helper()
	r, err := s.db.Exec(`INSERT INTO season(title_id, number) VALUES (?, ?)`, titleID, num)
	if err != nil {
		t.Fatal(err)
	}
	sid := ok(r.LastInsertId())
	r, err = s.db.Exec(`INSERT INTO episode(season_id, number) VALUES (?, 1)`, sid)
	if err != nil {
		t.Fatal(err)
	}
	eid := ok(r.LastInsertId())
	if conArchivo {
		ruta := "/s/" + strings.Repeat("x", 1) + "/" + string(rune('a'+num)) + "/" + string(rune('a'+int(titleID))) + ".mkv"
		if _, err := s.db.Exec(`INSERT INTO file(episode_id, path) VALUES (?, ?)`, eid, ruta); err != nil {
			t.Fatal(err)
		}
	}
}

// The column exists with an empty-string default and the index still exists.
func TestAceptacionTemporadasMigracion012(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "maku.db")
	db, err := sql.Open("sqlite", "file:"+ruta)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE schema_migrations (nombre TEXT PRIMARY KEY)`); err != nil {
		t.Fatal(err)
	}
	ficheros, err := migraciones.ReadDir("migraciones")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ficheros { // ReadDir returns entries sorted by name
		if f.Name() >= "012" {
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
	for _, q := range []string{
		`INSERT INTO cuenta(id, usuario, hash, creada) VALUES (1, 'ana', 'h', 1)`,
		`INSERT INTO solicitud(id, cuenta_id, kind, tmdb_id, titulo, estado, motivo, creada, actualizada)
			VALUES (1, 1, 'movie', 5, 'Peli', 'pendiente', '', 1, 1)`,
		`INSERT INTO solicitud(id, cuenta_id, kind, tmdb_id, titulo, estado, motivo, creada, actualizada)
			VALUES (2, 1, 'show', 7, 'Vieja', 'rechazada', 'no', 2, 2)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s, err := Abrir(ruta) // applies 012
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cerrar()

	esperadas := map[int64][2]string{1: {"Peli", "pendiente"}, 2: {"Vieja", "rechazada"}}
	rows, err := s.db.Query(`SELECT id, titulo, estado, temporadas FROM solicitud`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var id int64
		var titulo, estado, tmp string
		if err := rows.Scan(&id, &titulo, &estado, &tmp); err != nil {
			t.Fatal(err)
		}
		n++
		if w, ok := esperadas[id]; !ok || w != [2]string{titulo, estado} || tmp != "" {
			t.Errorf("row %d = %q %q temporadas %q; want %v and ''", id, titulo, estado, tmp, w)
		}
	}
	rows.Close()
	if n != 2 {
		t.Errorf("requests after migrating = %d, want 2", n)
	}
	var def string
	if err := s.db.QueryRow(`SELECT sql FROM sqlite_master WHERE type='index' AND name='solicitud_activa'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(def, "temporadas") {
		t.Errorf("index solicitud_activa does not include temporadas: %s", def)
	}
	if _, err := migraciones.ReadFile("migraciones/012_solicitud_temporadas.sql"); err != nil {
		t.Errorf("missing migration 012: %v", err)
	}
}

// Canonical form in the column and read as []int by all four readers.
func TestAceptacionTemporadasCanonicas(t *testing.T) {
	s := abrirTemp(t)
	c := aceptacionCuenta(s, "ana")
	id := ok(s.CrearSolicitud(aceptTempSol(c, "show", 10, []int{2, 1, 1})))
	var col string
	if err := s.db.QueryRow(`SELECT temporadas FROM solicitud WHERE id = ?`, id).Scan(&col); err != nil || col != "1,2" {
		t.Fatalf("column = %q, %v; want \"1,2\"", col, err)
	}
	want := []int{1, 2}
	porID, _, _ := s.SolicitudPorID(id)
	activa, _, _ := s.SolicitudActiva("show", 10)
	deCuenta := ok(s.SolicitudesDeCuenta(c))
	porEstado := ok(s.SolicitudesPorEstado("pendiente"))
	if !reflect.DeepEqual(porID.Temporadas, want) || !reflect.DeepEqual(activa.Temporadas, want) ||
		len(deCuenta) != 1 || !reflect.DeepEqual(deCuenta[0].Temporadas, want) ||
		len(porEstado) != 1 || !reflect.DeepEqual(porEstado[0].Temporadas, want) {
		t.Errorf("reads: %v %v %v %v; want %v", porID.Temporadas, activa.Temporadas, deCuenta, porEstado, want)
	}

	id2 := ok(s.CrearSolicitud(aceptTempSol(c, "movie", 11, nil)))
	var col2 string
	s.db.QueryRow(`SELECT temporadas FROM solicitud WHERE id = ?`, id2).Scan(&col2)
	x, _, _ := s.SolicitudPorID(id2)
	if col2 != "" || x.Temporadas != nil {
		t.Errorf("no seasons: column %q, value %#v; want '' and nil", col2, x.Temporadas)
	}
}

// Different sets coexist; the same set or the same movie is a duplicate.
func TestAceptacionTemporadasUnicidad(t *testing.T) {
	casos := []struct {
		nombre   string
		kind     string
		primera  []int
		segunda  []int
		repetida bool
	}{
		{"serie {1} y {2}", "show", []int{1}, []int{2}, false},
		{"serie {1} y [1,1]", "show", []int{1}, []int{1, 1}, true},
		{"misma película", "movie", nil, nil, true},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := abrirTemp(t)
			cu := aceptacionCuenta(s, "ana")
			if _, err := s.CrearSolicitud(aceptTempSol(cu, c.kind, 20, c.primera)); err != nil {
				t.Fatal(err)
			}
			_, err := s.CrearSolicitud(aceptTempSol(cu, c.kind, 20, c.segunda))
			if c.repetida != errors.Is(err, ErrSolicitudRepetida) || (!c.repetida && err != nil) {
				t.Errorf("err = %v; expected duplicate %v", err, c.repetida)
			}
		})
	}
}

// SolicitudesActivas excludes rejected ones, oldest first; empty is not nil.
func TestAceptacionSolicitudesActivas(t *testing.T) {
	s := abrirTemp(t)
	c := aceptacionCuenta(s, "ana")
	vacia, err := s.SolicitudesActivas("show", 30)
	if err != nil || vacia == nil || len(vacia) != 0 {
		t.Fatalf("no requests = %#v, %v", vacia, err)
	}
	a := ok(s.CrearSolicitud(aceptTempSol(c, "show", 30, []int{1})))
	b := ok(s.CrearSolicitud(aceptTempSol(c, "show", 30, []int{2})))
	r := ok(s.CrearSolicitud(aceptTempSol(c, "show", 30, []int{3})))
	ok(s.CrearSolicitud(aceptTempSol(c, "show", 31, []int{1})))
	for id, creada := range map[int64]int64{a: 100, b: 200, r: 150} {
		if _, err := s.db.Exec(`UPDATE solicitud SET creada=? WHERE id=?`, creada, id); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CambiarEstadoSolicitud(r, "rechazada", "no"); err != nil {
		t.Fatal(err)
	}
	got := aceptacionIDs(ok(s.SolicitudesActivas("show", 30)))
	if !aceptacionIgual(got, []int64{a, b}) {
		t.Errorf("SolicitudesActivas = %v, want %v", got, []int64{a, b})
	}
}

// TemporadasEnBiblioteca.
func TestAceptacionTemporadasEnBiblioteca(t *testing.T) {
	s := abrirTemp(t)
	id := aceptTempTitulo(t, s, "Serie", 40, 1)
	aceptTempTemporada(t, s, id, 3, true)
	aceptTempTemporada(t, s, id, 1, true)
	aceptTempTemporada(t, s, id, 2, false)
	sin := aceptTempTitulo(t, s, "NoIdent", 41, 0)
	aceptTempTemporada(t, s, sin, 1, true)

	casos := []struct {
		nombre string
		tmdb   int64
		quiere []int
	}{
		{"con archivos", 40, []int{1, 3}},
		{"inexistente", 999, nil},
		{"no identificado", 41, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			got, err := s.TemporadasEnBiblioteca(c.tmdb)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(c.quiere) || (len(got) > 0 && !reflect.DeepEqual(got, c.quiere)) {
				t.Errorf("TemporadasEnBiblioteca(%d) = %v, want %v", c.tmdb, got, c.quiere)
			}
		})
	}
}
