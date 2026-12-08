package store

import (
	"errors"
	"testing"
)

// CA-5: borrar una cuenta quita sus perfiles y progreso y deja intacta la otra.
func TestBorrarCuentaConProgreso(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/m"}))
	tit := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: "movie", Name: "P", Year: 2020}))
	fil := ok(s.InsertarFile(File{TitleID: tit, Path: "/m/a.mkv"}))
	a := ok(s.CrearCuenta(Cuenta{Usuario: "ana", Hash: "h", Rol: "usuario", Activa: true}))
	b := ok(s.CrearCuenta(Cuenta{Usuario: "beto", Hash: "h", Rol: "usuario", Activa: true}))
	if _, err := s.db.Exec(`INSERT INTO profile(name, cuenta_id) VALUES ('ana2', ?)`, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO progress(profile_id, file_id, position, duration, watched, updated_at)
		SELECT id, ?, 5, 100, 0, 1 FROM profile`, fil); err != nil {
		t.Fatal(err)
	}
	if err := s.BorrarCuenta(a); err != nil {
		t.Fatal(err)
	}
	if _, hay, err := s.CuentaPorID(a); hay || err != nil {
		t.Errorf("la cuenta sigue: %v, %v", hay, err)
	}
	var perfiles, progresos int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ?`, a).Scan(&perfiles); err != nil {
		t.Fatal(err)
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM progress`).Scan(&progresos); err != nil {
		t.Fatal(err)
	}
	if perfiles != 0 || progresos != 1 {
		t.Errorf("perfiles de la borrada = %d, progresos totales = %d; quería 0 y 1", perfiles, progresos)
	}
	if _, hay, _ := s.CuentaPorID(b); !hay {
		t.Error("la otra cuenta debería seguir")
	}
}

// Usuario repetido con otras mayúsculas: error y sin cambios en cuentas ni perfiles.
func TestCrearCuentaRepetidaSinMayusculas(t *testing.T) {
	s := abrirTemp(t)
	ok(s.CrearCuenta(Cuenta{Usuario: "Ana", Hash: "h", Rol: "usuario", Activa: true}))
	_, err := s.CrearCuenta(Cuenta{Usuario: "ANA", Hash: "h", Rol: "usuario", Activa: true})
	if !errors.Is(err, ErrUsuarioRepetido) {
		t.Fatalf("err = %v, quería ErrUsuarioRepetido", err)
	}
	if n := len(ok(s.ListarCuentas())); n != 1 {
		t.Errorf("cuentas = %d, quería 1", n)
	}
}
