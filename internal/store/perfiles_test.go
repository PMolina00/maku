package store

import (
	"errors"
	"reflect"
	"testing"
)

func cuentaDePrueba(t *testing.T, s *Store, usuario string) int64 {
	t.Helper()
	return ok(s.CrearCuenta(Cuenta{Usuario: usuario, Hash: "h", Rol: "usuario", Activa: true}))
}

// Create, query, list and edit.
func TestPerfilesCrudBasico(t *testing.T) {
	s := abrirTemp(t)
	a := cuentaDePrueba(t, s, "ana")
	b := cuentaDePrueba(t, s, "beto")
	id := ok(s.CrearPerfil(a, "peques", "rojo"))
	ok(s.CrearPerfil(b, "otro", "azul"))

	p, hay, err := s.PerfilDe(id)
	if err != nil || !hay || p != (Perfil{ID: id, CuentaID: a, Nombre: "peques", Color: "rojo"}) {
		t.Fatalf("PerfilDe = %+v, %v, %v", p, hay, err)
	}
	if _, hay, err := s.PerfilDe(9999); hay || err != nil {
		t.Errorf("PerfilDe missing = %v, %v", hay, err)
	}
	lista := ok(s.PerfilesDe(a))
	if len(lista) != 2 || lista[0].Nombre != "ana" || lista[1].ID != id {
		t.Errorf("PerfilesDe(a) = %+v", lista)
	}
	if err := s.EditarPerfil(id, "niños", "verde"); err != nil {
		t.Fatal(err)
	}
	if p, _, _ := s.PerfilDe(id); p.Nombre != "niños" || p.Color != "verde" {
		t.Errorf("after edit = %+v", p)
	}
	if err := s.EditarPerfil(9999, "x", ""); err == nil {
		t.Error("editing a missing id should fail")
	}
}

// The seventh profile is rejected.
func TestCrearPerfilLimite(t *testing.T) {
	s := abrirTemp(t)
	a := cuentaDePrueba(t, s, "ana")
	for _, n := range []string{"p2", "p3", "p4", "p5", "p6"} {
		ok(s.CrearPerfil(a, n, ""))
	}
	if _, err := s.CrearPerfil(a, "p7", ""); !errors.Is(err, ErrDemasiadosPerfiles) {
		t.Fatalf("err = %v, want ErrDemasiadosPerfiles", err)
	}
	if n := len(ok(s.PerfilesDe(a))); n != 6 {
		t.Errorf("profiles = %d, want 6", n)
	}
}

// The last profile cannot be deleted.
func TestBorrarUltimoPerfil(t *testing.T) {
	s := abrirTemp(t)
	a := cuentaDePrueba(t, s, "ana")
	unico := ok(s.PerfilesDe(a))[0].ID
	if err := s.BorrarPerfil(unico); !errors.Is(err, ErrUltimoPerfil) {
		t.Fatalf("err = %v, want ErrUltimoPerfil", err)
	}
	if _, hay, _ := s.PerfilDe(unico); !hay {
		t.Error("the profile should not have been deleted")
	}
}

// Deleting a profile deletes its progress and leaves other profiles and accounts alone.
func TestBorrarPerfilConProgreso(t *testing.T) {
	s := abrirTemp(t)
	a := cuentaDePrueba(t, s, "ana")
	b := cuentaDePrueba(t, s, "beto")
	p1 := ok(s.PerfilesDe(a))[0].ID
	p2 := ok(s.CrearPerfil(a, "peques", ""))
	antes := ok(s.PerfilesDe(b))
	for _, q := range []string{
		`INSERT INTO library(id, kind, root) VALUES (1, 'movie', '/m')`,
		`INSERT INTO title(id, library_id, kind, name) VALUES (1, 1, 'movie', 't')`,
		`INSERT INTO file(id, title_id, path) VALUES (1, 1, '/m/t.mkv')`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []int64{p1, p2} {
		if _, err := s.db.Exec(`INSERT INTO progress(profile_id, file_id, updated_at) VALUES (?, 1, 0)`, p); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.BorrarPerfil(p1); err != nil {
		t.Fatal(err)
	}
	if _, hay, _ := s.PerfilDe(p1); hay {
		t.Error("PerfilDe(p1) should return false")
	}
	var n1, n2 int
	for p, n := range map[int64]*int{p1: &n1, p2: &n2} {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM progress WHERE profile_id = ?`, p).Scan(n); err != nil {
			t.Fatal(err)
		}
	}
	if n1 != 0 || n2 != 1 {
		t.Errorf("progress p1 = %d, p2 = %d; want 0 and 1", n1, n2)
	}
	if despues := ok(s.PerfilesDe(b)); !reflect.DeepEqual(antes, despues) {
		t.Errorf("b's profiles changed: %+v -> %+v", antes, despues)
	}
}

// Name validation on create and edit.
func TestNombrePerfil(t *testing.T) {
	s := abrirTemp(t)
	a := cuentaDePrueba(t, s, "ana")
	b := cuentaDePrueba(t, s, "beto")
	id := ok(s.CrearPerfil(a, "peques", ""))
	casos := []struct {
		nombre    string
		cuenta    int64
		editar    bool
		quiereErr bool
	}{
		{"", a, false, true},
		{"   ", a, false, true},
		{"peques", a, false, true},
		{"peques", b, false, false},
		{"", a, true, true},
		{"ana", a, true, true},
		{"peques", a, true, false},
	}
	for _, c := range casos {
		var err error
		if c.editar {
			err = s.EditarPerfil(id, c.nombre, "x")
		} else {
			_, err = s.CrearPerfil(c.cuenta, c.nombre, "x")
		}
		if (err != nil) != c.quiereErr {
			t.Errorf("%+v: err = %v", c, err)
		}
	}
	if n := len(ok(s.PerfilesDe(a))); n != 2 {
		t.Errorf("a's profiles = %d, want 2", n)
	}
}

// A name already used by another profile of the account is rejected with ErrNombrePerfilRepetido,
// both on create and on edit; other accounts may reuse it.
func TestNombrePerfilRepetido(t *testing.T) {
	s := abrirTemp(t)
	a := cuentaDePrueba(t, s, "ana")
	b := cuentaDePrueba(t, s, "beto")
	ok(s.CrearPerfil(a, "peques", ""))
	otro := ok(s.CrearPerfil(a, "otro", ""))
	if _, err := s.CrearPerfil(a, "peques", ""); !errors.Is(err, ErrNombrePerfilRepetido) {
		t.Errorf("create: err = %v, want ErrNombrePerfilRepetido", err)
	}
	if err := s.EditarPerfil(otro, "peques", ""); !errors.Is(err, ErrNombrePerfilRepetido) {
		t.Errorf("edit: err = %v, want ErrNombrePerfilRepetido", err)
	}
	if _, err := s.CrearPerfil(b, "peques", ""); err != nil {
		t.Errorf("another account: %v", err)
	}
}
