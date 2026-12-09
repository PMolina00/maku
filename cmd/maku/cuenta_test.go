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
		t.Error("u1's session should have been closed")
	}
	if !a.Valida(tokens[1]) {
		t.Error("u2's session should still be valid")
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
		t.Errorf("error = %v, want ErrUsuarioRepetido", err)
	}
}

func TestCuentaArgumentosInvalidos(t *testing.T) {
	for _, args := range [][]string{nil, {"borrar"}, {"clave"}, {"clave", "--stdin"}, {"crear"}, {"crear", "--admin"}} {
		if err := cuenta(args, strings.NewReader(""), io.Discard); err == nil {
			t.Errorf("%v: expected an error", args)
		}
	}
}

// maku cuenta crear validates the username with the same rule as the web sign-up.
func TestCuentaCrearValidaUsuario(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "maku.yaml")
	if err := os.WriteFile(cfg, []byte("raices: ["+dir+"]\ndir_datos: "+dir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{"ab", "con espacio", "ñandú", strings.Repeat("a", 33)} {
		err := cuenta([]string{"crear", u, "--stdin", "--config", cfg}, strings.NewReader("clavebuena\n"), io.Discard)
		if !errors.Is(err, auth.ErrUsuarioCaracteres) && !errors.Is(err, auth.ErrUsuarioLongitud) {
			t.Errorf("create %q: error = %v, want invalid username", u, err)
		}
	}
}

// crear and clave work even if dir_datos does not exist yet (it is created, as on startup).
func TestCuentaCreaDirDatosSiFalta(t *testing.T) {
	base := t.TempDir()
	datos := filepath.Join(base, "no", "existe")
	cfg := filepath.Join(base, "maku.yaml")
	if err := os.WriteFile(cfg, []byte("raices: ["+base+"]\ndir_datos: "+datos+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := cuenta([]string{"clave", "nadie", "--stdin", "--config", cfg}, strings.NewReader("clavebuena\n"), io.Discard); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("clave without dir_datos: %v, want account does not exist", err)
	}
	if err := cuenta([]string{"crear", "usu2", "--stdin", "--config", cfg}, strings.NewReader("clavebuena\n"), io.Discard); err != nil {
		t.Fatalf("crear without dir_datos: %v", err)
	}
	if _, err := os.Stat(filepath.Join(datos, "maku.db")); err != nil {
		t.Fatal(err)
	}
}

// the startup warning appears only if nobody can log in, not because auth.password_hash is empty.
func TestAvisoSinAccesoSoloSinCuentasActivas(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "maku.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	if aviso, err := avisoSinAcceso(st); err != nil || aviso == "" {
		t.Fatalf("no accounts: %q %v, want warning", aviso, err)
	}
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: false, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if aviso, err := avisoSinAcceso(st); err != nil || aviso == "" {
		t.Fatalf("only an inactive account: %q %v, want warning", aviso, err)
	}
	c, _, _ := st.CuentaPorID(id)
	c.Activa = true
	if err := st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	if aviso, err := avisoSinAcceso(st); err != nil || aviso != "" {
		t.Fatalf("with an active account (and no password_hash): %q %v, want no warning", aviso, err)
	}
}
