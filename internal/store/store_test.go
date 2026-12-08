package store

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

func abrirTemp(t *testing.T) *Store {
	t.Helper()
	s, err := Abrir(filepath.Join(t.TempDir(), "maku.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Cerrar() })
	return s
}

// ok devuelve v o aborta el test (con panic) si hubo error.
func ok[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func TestMigrarIdempotente(t *testing.T) {
	s := abrirTemp(t)
	if err := s.Migrar(); err != nil {
		t.Fatalf("segunda migración: %v", err)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations`).Scan(&n)
	ficheros := ok(migraciones.ReadDir("migraciones"))
	if n != len(ficheros) {
		t.Fatalf("migraciones registradas = %d, quería %d", n, len(ficheros))
	}
	for _, tabla := range []string{"keyframes", "profile", "progress", "track_choice", "device", "auth_session"} {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + tabla).Scan(&n); err != nil {
			t.Errorf("falta la tabla %s: %v", tabla, err)
		}
	}
}

// La 009 sobre una base en la 008 crea cuenta y columnas, vacía las sesiones y conserva los datos.
func TestMigracion009ConservaDatos(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "maku.db")
	db := ok(sql.Open("sqlite", "file:"+ruta+"?_pragma=foreign_keys(1)"))
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	exec(`CREATE TABLE schema_migrations (nombre TEXT PRIMARY KEY)`)
	for _, f := range ok(migraciones.ReadDir("migraciones")) {
		if f.Name() >= "009" {
			continue
		}
		exec(string(ok(migraciones.ReadFile("migraciones/" + f.Name()))))
		if _, err := db.Exec(`INSERT INTO schema_migrations(nombre) VALUES (?)`, f.Name()); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO library(id, kind, root) VALUES (1, 'movies', '/m')`)
	exec(`INSERT INTO title(id, library_id, kind, name) VALUES (1, 1, 'movie', 'Peli')`)
	exec(`INSERT INTO file(id, title_id, path) VALUES (1, 1, '/m/a.mkv')`)
	exec(`INSERT INTO profile(id, name) VALUES (1, 'Principal')`)
	exec(`INSERT INTO progress(profile_id, file_id, position, duration, watched, updated_at) VALUES (1, 1, 20, 100, 0, 1)`)
	exec(`INSERT INTO mi_lista(title_id, alta) VALUES (1, 1)`)
	exec(`INSERT INTO auth_session(hash, exp) VALUES ('h', 99999999999)`)
	db.Close()

	s := ok(Abrir(ruta))
	defer s.Cerrar()
	for _, q := range []string{
		`SELECT COUNT(*) FROM cuenta`,
		`SELECT COUNT(*) FROM auth_session`,
		`SELECT COUNT(cuenta_id) + COUNT(perfil_id) FROM auth_session`,
		`SELECT COUNT(cuenta_id) FROM profile`,
	} {
		var n int
		if err := s.db.QueryRow(q).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s = %d, %v; quería 0", q, n, err)
		}
	}
	for _, tabla := range []string{"title", "progress", "mi_lista"} {
		var n int
		s.db.QueryRow(`SELECT COUNT(*) FROM ` + tabla).Scan(&n)
		if n != 1 {
			t.Errorf("%s tiene %d filas, quería 1", tabla, n)
		}
	}
}

// exec ejecuta una sentencia sobre la base del store o falla el test.
func exec(t *testing.T, s *Store, q string, args ...any) {
	t.Helper()
	if _, err := s.db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestSesionDe(t *testing.T) {
	s := abrirTemp(t)
	cuenta := ok(s.CrearCuenta(cuentaDe("ana", "usuario", false, true)))
	perfil := ok(s.db.Exec(`INSERT INTO profile(name, cuenta_id) VALUES ('P', ?)`, cuenta))
	pid := ok(perfil.LastInsertId())
	ahora := time.Now()
	exec(t, s, `INSERT INTO auth_session(hash, exp, cuenta_id, perfil_id) VALUES ('vigente', ?, ?, ?)`, ahora.Add(time.Hour).Unix(), cuenta, pid)
	exec(t, s, `INSERT INTO auth_session(hash, exp, cuenta_id) VALUES ('sinperfil', ?, ?)`, ahora.Add(time.Hour).Unix(), cuenta)
	exec(t, s, `INSERT INTO auth_session(hash, exp, cuenta_id, perfil_id) VALUES ('caducada', ?, ?, ?)`, ahora.Add(-time.Hour).Unix(), cuenta, pid)
	casos := []struct {
		hash   string
		cuenta int64
		perfil int64
		existe bool
	}{
		{"vigente", cuenta, pid, true},
		{"sinperfil", cuenta, 0, true},
		{"caducada", 0, 0, false},
		{"inexistente", 0, 0, false},
	}
	for _, c := range casos {
		cu, p, existe, err := s.SesionDe(c.hash, ahora)
		if err != nil || cu != c.cuenta || p != c.perfil || existe != c.existe {
			t.Errorf("%s: %d, %d, %v, %v", c.hash, cu, p, existe, err)
		}
	}
}

func TestCrearSesionPerfilCeroEsNull(t *testing.T) {
	s := abrirTemp(t)
	cuenta := ok(s.CrearCuenta(cuentaDe("ana", "usuario", false, true)))
	if err := s.CrearSesion("h0", cuenta, 0, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM auth_session WHERE hash = 'h0' AND perfil_id IS NULL`); n != 1 {
		t.Errorf("sesiones con perfil NULL = %d, quería 1", n)
	}
}

func TestBorrarSesionesDeCuenta(t *testing.T) {
	s := abrirTemp(t)
	a := ok(s.CrearCuenta(cuentaDe("a", "usuario", false, true)))
	b := ok(s.CrearCuenta(cuentaDe("b", "usuario", false, true)))
	exp := time.Now().Add(time.Hour).Unix()
	for h, c := range map[string]int64{"a1": a, "a2": a, "b1": b} {
		exec(t, s, `INSERT INTO auth_session(hash, exp, cuenta_id) VALUES (?, ?, ?)`, h, exp, c)
	}
	if err := s.BorrarSesionesDeCuenta(a); err != nil {
		t.Fatal(err)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM auth_session WHERE cuenta_id = ?`, a); n != 0 {
		t.Errorf("quedan %d sesiones de a", n)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM auth_session WHERE cuenta_id = ?`, b); n != 1 {
		t.Errorf("sesiones de b = %d, quería 1", n)
	}
	if err := s.BorrarSesionesDeCuenta(a); err != nil {
		t.Errorf("sin sesiones: %v", err)
	}
}

func TestPrimerPerfilDe(t *testing.T) {
	s := abrirTemp(t)
	cuenta := ok(s.CrearCuenta(cuentaDe("ana", "usuario", false, true)))
	exec(t, s, `DELETE FROM profile WHERE cuenta_id = ?`, cuenta)
	if _, hay, err := s.PrimerPerfilDe(cuenta); hay || err != nil {
		t.Fatalf("sin perfiles: %v, %v", hay, err)
	}
	exec(t, s, `INSERT INTO profile(id, name, cuenta_id) VALUES (50, 'B', ?), (40, 'A', ?)`, cuenta, cuenta)
	if id, hay, err := s.PrimerPerfilDe(cuenta); id != 40 || !hay || err != nil {
		t.Errorf("con perfiles: %d, %v, %v; quería 40", id, hay, err)
	}
}

func TestWALActivo(t *testing.T) {
	s := abrirTemp(t)
	var modo string
	s.db.QueryRow(`PRAGMA journal_mode`).Scan(&modo)
	if modo != "wal" {
		t.Fatalf("journal_mode = %q, quería wal", modo)
	}
}

func TestCRUDYCascada(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/m"}))
	if l := ok(s.ObtenerLibrary(lib)); l.Root != "/m" {
		t.Fatalf("library = %+v", l)
	}
	tit := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "show", Name: "Serie", Year: 2020}))
	if x := ok(s.ObtenerTitle(tit)); x.Name != "Serie" || x.Year != 2020 {
		t.Fatalf("title = %+v", x)
	}
	sea := ok(s.InsertarSeason(Season{TitleID: tit, Number: 1}))
	if x := ok(s.ObtenerSeason(sea)); x.Number != 1 {
		t.Fatalf("season = %+v", x)
	}
	ep := ok(s.InsertarEpisode(Episode{SeasonID: sea, Number: 2, Name: "Dos"}))
	if x := ok(s.ObtenerEpisode(ep)); x.Name != "Dos" {
		t.Fatalf("episode = %+v", x)
	}
	fil := ok(s.InsertarFile(File{EpisodeID: ep, Path: "/m/a.mkv", Size: 9, Duration: 1.5, Container: "mkv"}))
	if x := ok(s.ObtenerFile(fil)); x.EpisodeID != ep || x.TitleID != 0 || x.Duration != 1.5 {
		t.Fatalf("file = %+v", x)
	}
	st := ok(s.InsertarStream(Stream{FileID: fil, Idx: 1, Type: "a", Codec: "opus", Channels: 2, Lang: "es", Default: true}))
	if x := ok(s.ObtenerStream(st)); x.Codec != "opus" || !x.Default || x.Forced {
		t.Fatalf("stream = %+v", x)
	}

	// Cascada: borrar el file borra sus streams.
	if err := s.BorrarFile(fil); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ObtenerStream(st); err == nil {
		t.Fatal("el stream sigue existiendo tras borrar su file")
	}
	// Borrado del resto de entidades.
	for _, b := range []func() error{
		func() error { return s.BorrarStream(st) },
		func() error { return s.BorrarEpisode(ep) }, func() error { return s.BorrarSeason(sea) },
		func() error { return s.BorrarTitle(tit) }, func() error { return s.BorrarLibrary(lib) },
	} {
		if err := b(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.ObtenerLibrary(lib); err == nil {
		t.Fatal("la library sigue existiendo")
	}
}

func TestKeyframes(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/m"}))
	tit := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "P", Year: 2020}))
	fil := ok(s.InsertarFile(File{TitleID: tit, Path: "/m/a.mkv"}))
	if _, hay, err := s.ObtenerKeyframes(fil); hay || err != nil {
		t.Fatalf("sin guardar: %v, %v", hay, err)
	}
	for _, b := range []string{"uno", "dos"} { // la segunda guarda reemplaza
		if err := s.GuardarKeyframes(fil, []byte(b)); err != nil {
			t.Fatal(err)
		}
	}
	if b, hay, err := s.ObtenerKeyframes(fil); string(b) != "dos" || !hay || err != nil {
		t.Fatalf("obtener = %q, %v, %v", b, hay, err)
	}
	if err := s.ActualizarFile(fil, 1, 1); err != nil { // un cambio de archivo invalida el índice
		t.Fatal(err)
	}
	if _, hay, _ := s.ObtenerKeyframes(fil); hay {
		t.Fatal("el índice sobrevive a ActualizarFile")
	}
	s.GuardarKeyframes(fil, []byte("x"))
	if err := s.BorrarFile(fil); err != nil {
		t.Fatal(err)
	}
	if _, hay, _ := s.ObtenerKeyframes(fil); hay {
		t.Fatal("el índice sobrevive al borrado del file (cascada)")
	}
}

// Con otra conexión escribiendo, una transacción que empieza leyendo (CrearCuenta) espera a
// busy_timeout en vez de fallar con SQLITE_BUSY al promocionar el bloqueo (fallo D1).
func TestCrearCuentaEsperaAOtraEscritura(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "maku.db")
	s, err := Abrir(ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cerrar()
	otra := ok(sql.Open("sqlite", "file:"+ruta+"?_pragma=busy_timeout(5000)"))
	defer otra.Close()
	conn := ok(otra.Conn(context.Background()))
	defer conn.Close()
	if _, err := conn.ExecContext(context.Background(), `BEGIN IMMEDIATE`); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(context.Background(), `INSERT INTO profile(name) VALUES ('otro')`); err != nil {
		t.Fatal(err)
	}
	res := make(chan error, 1)
	go func() {
		_, err := s.CrearCuenta(Cuenta{Usuario: "admin", Hash: "x", Rol: "admin", Activa: true, Creada: 1})
		res <- err
	}()
	// Mientras la otra conexión tiene el bloqueo, CrearCuenta no puede terminar: si lo hace, falló.
	select {
	case err := <-res:
		t.Fatalf("CrearCuenta terminó con el bloqueo tomado por otra conexión: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	if _, err := conn.ExecContext(context.Background(), `COMMIT`); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-res:
		if err != nil {
			t.Fatalf("CrearCuenta tras liberar el bloqueo: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("CrearCuenta no terminó tras liberar el bloqueo")
	}
}
