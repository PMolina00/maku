package store

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// contar devuelve COUNT(*) de una consulta.
func contar(t *testing.T, s *Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

func tieneColumna(t *testing.T, s *Store, tabla, col string) bool {
	t.Helper()
	rows, err := s.db.Query(`PRAGMA table_info(` + tabla + `)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid, notnull, pk int
		var nombre, tipo string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &nombre, &tipo, &notnull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		if nombre == col {
			return true
		}
	}
	return false
}

// CA-1: la 009 sobre una base en la 008 crea cuenta y columnas, vacía auth_session y conserva datos.
func TestAceptacionMigracion009(t *testing.T) {
	ruta := filepath.Join(t.TempDir(), "maku.db")
	db, err := sql.Open("sqlite", "file:"+ruta+"?_pragma=foreign_keys(1)")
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
	for _, f := range ficheros { // ReadDir devuelve ordenado por nombre
		if f.Name() >= "009" {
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
	for _, q := range []string{
		`INSERT INTO library(id, kind, root) VALUES (1, 'movies', '/m')`,
		`INSERT INTO title(id, library_id, kind, name) VALUES (1, 1, 'movie', 'Peli')`,
		`INSERT INTO file(id, title_id, path) VALUES (1, 1, '/m/a.mkv')`,
		`INSERT INTO profile(id, name) VALUES (1, 'Principal')`,
		`INSERT INTO progress(profile_id, file_id, position, duration, watched, updated_at) VALUES (1, 1, 20, 100, 0, 1)`,
		`INSERT INTO mi_lista(title_id, alta) VALUES (1, 1)`,
		`INSERT INTO auth_session(hash, exp) VALUES ('h', 99999999999)`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	s, err := Abrir(ruta) // aplica la 009
	if err != nil {
		t.Fatal(err)
	}
	defer s.Cerrar()

	if n := contar(t, s, `SELECT COUNT(*) FROM cuenta`); n != 0 {
		t.Errorf("cuenta debería existir y estar vacía, filas = %d", n)
	}
	for _, c := range [][2]string{{"profile", "cuenta_id"}, {"auth_session", "cuenta_id"}, {"auth_session", "perfil_id"}} {
		if !tieneColumna(t, s, c[0], c[1]) {
			t.Errorf("falta la columna %s.%s", c[0], c[1])
		}
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM auth_session`); n != 0 {
		t.Errorf("auth_session tiene %d filas, quería 0", n)
	}
	for _, tabla := range []string{"title", "progress", "mi_lista"} {
		if n := contar(t, s, `SELECT COUNT(*) FROM `+tabla); n != 1 {
			t.Errorf("%s tiene %d filas tras migrar, quería 1", tabla, n)
		}
	}
}

// CA-2: store_test.go compara con los archivos embebidos, no con el literal 8; hay 9 migraciones.
func TestAceptacionContarMigraciones(t *testing.T) {
	s := abrirTemp(t)
	ficheros, err := migraciones.ReadDir("migraciones")
	if err != nil {
		t.Fatal(err)
	}
	if len(ficheros) < 9 {
		t.Errorf("archivos embebidos = %d, quería al menos 9", len(ficheros))
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM schema_migrations`); n != len(ficheros) {
		t.Errorf("aplicadas = %d, embebidas = %d", n, len(ficheros))
	}
	src, err := os.ReadFile("store_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, malo := range []string{"n != 8", "quería 8", "!= 8"} {
		if strings.Contains(string(src), malo) {
			t.Errorf("store_test.go aún contiene el literal %q", malo)
		}
	}
}

func cuentaDe(usuario, rol string, admin, activa bool) Cuenta {
	return Cuenta{Usuario: usuario, Hash: "hash-" + usuario, Rol: rol, Administrar: admin,
		Solicitar: true, AutoAprobar: false, Activa: activa, Creada: 1700000000}
}

// CA-3: ida y vuelta, inexistentes, listar, actualizar y ContarAdmins.
func TestAceptacionCuentasConsultas(t *testing.T) {
	s := abrirTemp(t)
	c := cuentaDe("Ana", "admin", true, true)
	id := ok(s.CrearCuenta(c))
	c.ID = id

	for nombre, busca := range map[string]func() (Cuenta, bool, error){
		"usuario": func() (Cuenta, bool, error) { return s.CuentaPorUsuario("ana") },
		"id":      func() (Cuenta, bool, error) { return s.CuentaPorID(id) },
	} {
		got, hay, err := busca()
		if err != nil || !hay || got != c {
			t.Errorf("por %s: %+v, %v, %v; quería %+v, true, nil", nombre, got, hay, err, c)
		}
	}
	if got, hay, err := s.CuentaPorUsuario("nadie"); err != nil || hay || got != (Cuenta{}) {
		t.Errorf("usuario inexistente: %+v, %v, %v", got, hay, err)
	}
	if got, hay, err := s.CuentaPorID(id + 1000); err != nil || hay || got != (Cuenta{}) {
		t.Errorf("id inexistente: %+v, %v, %v", got, hay, err)
	}
	lista := ok(s.ListarCuentas())
	if len(lista) != 1 || lista[0] != c {
		t.Errorf("ListarCuentas = %+v", lista)
	}

	c.Hash, c.Rol, c.Administrar, c.Solicitar, c.AutoAprobar = "otro-hash", "usuario", false, false, true
	if err := s.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	if got, hay, err := s.CuentaPorID(id); err != nil || !hay || got != c {
		t.Errorf("tras actualizar: %+v, %v, %v; quería %+v", got, hay, err, c)
	}

	// ContarAdmins: 1 admin activa, 1 admin inactiva, 1 activa con otro rol.
	s2 := abrirTemp(t)
	for _, x := range []Cuenta{
		cuentaDe("admin1", "admin", true, true),
		cuentaDe("admin2", "admin", true, false),
		cuentaDe("otro", "usuario", false, true),
	} {
		ok(s2.CrearCuenta(x))
	}
	if n := ok(s2.ContarAdmins()); n != 1 {
		t.Errorf("ContarAdmins = %d, quería 1", n)
	}
}

// CA-4: adopción del perfil sin cuenta de menor id, creación y usuario repetido.
func TestAceptacionCrearCuentaPerfil(t *testing.T) {
	s := abrirTemp(t)
	for _, id := range []int{3, 5} {
		if _, err := s.db.Exec(`INSERT INTO profile(id, name) VALUES (?, 'Viejo')`, id); err != nil {
			t.Fatal(err)
		}
	}
	id := ok(s.CrearCuenta(cuentaDe("ana", "admin", true, true)))
	var cuenta sql.NullInt64
	var nombre string
	if err := s.db.QueryRow(`SELECT cuenta_id, name FROM profile WHERE id=3`).Scan(&cuenta, &nombre); err != nil {
		t.Fatal(err)
	}
	if !cuenta.Valid || cuenta.Int64 != id || nombre != "ana" {
		t.Errorf("perfil 3: cuenta_id=%v nombre=%q; quería %d y \"ana\"", cuenta, nombre, id)
	}
	if err := s.db.QueryRow(`SELECT cuenta_id FROM profile WHERE id=5`).Scan(&cuenta); err != nil || cuenta.Valid {
		t.Errorf("el perfil 5 debería seguir sin cuenta: %v, %v", cuenta, err)
	}

	// Sin perfiles libres: se crea uno nuevo.
	s2 := abrirTemp(t)
	id2 := ok(s2.CrearCuenta(cuentaDe("luis", "usuario", false, true)))
	if n := contar(t, s2, `SELECT COUNT(*) FROM profile`); n != 1 {
		t.Errorf("perfiles = %d, quería 1", n)
	}
	if n := contar(t, s2, `SELECT COUNT(*) FROM profile WHERE cuenta_id=? AND name='luis'`, id2); n != 1 {
		t.Errorf("no hay perfil 'luis' ligado a la cuenta %d", id2)
	}

	// Usuario repetido (sin distinguir mayúsculas): error y nada cambia.
	cuentas, perfiles := contar(t, s2, `SELECT COUNT(*) FROM cuenta`), contar(t, s2, `SELECT COUNT(*) FROM profile`)
	_, err := s2.CrearCuenta(cuentaDe("luis", "usuario", false, true))
	if !errors.Is(err, ErrUsuarioRepetido) {
		t.Fatalf("err = %v, quería ErrUsuarioRepetido", err)
	}
	if n := contar(t, s2, `SELECT COUNT(*) FROM cuenta`); n != cuentas {
		t.Errorf("cuentas %d -> %d", cuentas, n)
	}
	if n := contar(t, s2, `SELECT COUNT(*) FROM profile`); n != perfiles {
		t.Errorf("perfiles %d -> %d", perfiles, n)
	}
}

// CA-5: BorrarCuenta borra sus perfiles y su progreso, y no toca los de otra cuenta.
func TestAceptacionBorrarCuentaCascada(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/m"}))
	tit := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "P", Year: 2020}))
	fil := ok(s.InsertarFile(File{TitleID: tit, Path: "/m/a.mkv"}))

	a := ok(s.CrearCuenta(cuentaDe("ana", "usuario", false, true)))
	b := ok(s.CrearCuenta(cuentaDe("beto", "usuario", false, true)))
	// ana ya tiene 1 perfil; añadimos otro. Cada perfil recibe progreso.
	if _, err := s.db.Exec(`INSERT INTO profile(name, cuenta_id) VALUES ('ana2', ?)`, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO progress(profile_id, file_id, position, duration, watched, updated_at)
		SELECT id, ?, 5, 100, 0, 1 FROM profile`, fil); err != nil {
		t.Fatal(err)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM profile WHERE cuenta_id=?`, a); n != 2 {
		t.Fatalf("perfiles de ana = %d, quería 2", n)
	}

	if err := s.BorrarCuenta(a); err != nil {
		t.Fatal(err)
	}
	if _, hay, err := s.CuentaPorID(a); hay || err != nil {
		t.Errorf("la cuenta sigue: %v, %v", hay, err)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM profile WHERE cuenta_id=?`, a); n != 0 {
		t.Errorf("perfiles de la cuenta borrada = %d", n)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM progress WHERE profile_id NOT IN (SELECT id FROM profile WHERE cuenta_id=?)`, b); n != 0 {
		t.Errorf("progreso huérfano o ajeno = %d", n)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM profile WHERE cuenta_id=?`, b); n != 1 {
		t.Errorf("perfiles de beto = %d, quería 1", n)
	}
	if n := contar(t, s, `SELECT COUNT(*) FROM progress WHERE profile_id IN (SELECT id FROM profile WHERE cuenta_id=?)`, b); n != 1 {
		t.Errorf("progreso de beto = %d, quería 1", n)
	}
}
