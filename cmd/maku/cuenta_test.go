package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

func TestCuentaClaveSoloCierraSusSesiones(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "maku.yaml")
	if err := os.WriteFile(cfg, []byte("raices: ["+dir+"]\ndir_datos: "+dir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Abrir(filepath.Join(dir, "maku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	a := auth.Nuevo("", st)
	var tokens []string
	for i, u := range []string{"u1", "usu2"} {
		id, err := st.CrearCuenta(store.Cuenta{Usuario: u, Hash: "x", Rol: "usuario", Activa: true, Creada: int64(i + 1)})
		if err != nil {
			t.Fatal(err)
		}
		tk, err := a.NuevaSesionDe(id)
		if err != nil {
			t.Fatal(err)
		}
		tokens = append(tokens, tk)
	}

	if err := cuenta([]string{"clave", "u1", "--stdin", "--config", cfg}, strings.NewReader("nuevaclave1\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	if a.Valida(tokens[0]) {
		t.Error("la sesión de u1 debía cerrarse")
	}
	if !a.Valida(tokens[1]) {
		t.Error("la sesión de u2 debía seguir válida")
	}
}

func TestCuentaCrearRepetidoDevuelveErrUsuarioRepetido(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "maku.yaml")
	if err := os.WriteFile(cfg, []byte("raices: ["+dir+"]\ndir_datos: "+dir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	args := []string{"crear", "usu2", "--stdin", "--config", cfg}
	if err := cuenta(args, strings.NewReader("clavebuena\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	err := cuenta(args, strings.NewReader("clavebuena\n"), io.Discard)
	if !errors.Is(err, store.ErrUsuarioRepetido) {
		t.Errorf("error = %v, quería ErrUsuarioRepetido", err)
	}
}

func TestCuentaArgumentosInvalidos(t *testing.T) {
	for _, args := range [][]string{nil, {"borrar"}, {"clave"}, {"clave", "--stdin"}, {"crear"}, {"crear", "--admin"}} {
		if err := cuenta(args, strings.NewReader(""), io.Discard); err == nil {
			t.Errorf("%v: debía dar error", args)
		}
	}
}

// maku cuenta crear valida el usuario con la misma regla que el alta web.
func TestCuentaCrearValidaUsuario(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "maku.yaml")
	if err := os.WriteFile(cfg, []byte("raices: ["+dir+"]\ndir_datos: "+dir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"ab", "con espacio", "ñandú", strings.Repeat("a", 33)} {
		err := cuenta([]string{"crear", u, "--stdin", "--config", cfg}, strings.NewReader("clavebuena\n"), io.Discard)
		if !errors.Is(err, auth.ErrUsuarioCaracteres) && !errors.Is(err, auth.ErrUsuarioLongitud) {
			t.Errorf("crear %q: error = %v, quería usuario no válido", u, err)
		}
	}
}

// D8: crear y clave funcionan aunque dir_datos aún no exista (se crea, como al arrancar).
func TestCuentaCreaDirDatosSiFalta(t *testing.T) {
	base := t.TempDir()
	datos := filepath.Join(base, "no", "existe")
	cfg := filepath.Join(base, "maku.yaml")
	if err := os.WriteFile(cfg, []byte("raices: ["+base+"]\ndir_datos: "+datos+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cuenta([]string{"clave", "nadie", "--stdin", "--config", cfg}, strings.NewReader("clavebuena\n"), io.Discard); err == nil || !strings.Contains(err.Error(), "no existe") {
		t.Fatalf("clave sin dir_datos: %v, quería que la cuenta no existe", err)
	}
	if err := cuenta([]string{"crear", "usu2", "--stdin", "--config", cfg}, strings.NewReader("clavebuena\n"), io.Discard); err != nil {
		t.Fatalf("crear sin dir_datos: %v", err)
	}
	if _, err := os.Stat(filepath.Join(datos, "maku.db")); err != nil {
		t.Fatal(err)
	}
}

// D9: el aviso de arranque sale solo si nadie puede entrar, no por tener auth.password_hash vacío.
func TestAvisoSinAccesoSoloSinCuentasActivas(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "maku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	if aviso, err := avisoSinAcceso(st); err != nil || aviso == "" {
		t.Fatalf("sin cuentas: %q %v, quería aviso", aviso, err)
	}
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: false, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if aviso, err := avisoSinAcceso(st); err != nil || aviso == "" {
		t.Fatalf("solo una cuenta inactiva: %q %v, quería aviso", aviso, err)
	}
	c, _, _ := st.CuentaPorID(id)
	c.Activa = true
	if err := st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	if aviso, err := avisoSinAcceso(st); err != nil || aviso != "" {
		t.Fatalf("con una cuenta activa (y sin password_hash): %q %v, no quería aviso", aviso, err)
	}
}
