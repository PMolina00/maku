package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// aceptEntorno prepares a data directory with a configuration and a database, and
// returns the configuration path and the database path.
func aceptEntorno(t *testing.T) (cfgPath, dbPath string) {
	t.Helper()
	dir := t.TempDir()
	cfgPath = filepath.Join(dir, "maku.yaml")
	cfg := "raices: [" + dir + "]\ndir_datos: " + dir + "\n"
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	return cfgPath, filepath.Join(dir, "maku.db")
}

// aceptAbrir opens the database and closes it when the test ends.
func aceptAbrir(t *testing.T, dbPath string) *store.Store {
	t.Helper()
	st, err := store.Abrir(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	return st
}

// aceptSembrar creates an account with the given password and returns its id and a session token.
func aceptSembrar(t *testing.T, dbPath, usuario, pass string) (id int64, token string) {
	t.Helper()
	st, err := store.Abrir(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	h, err := bcrypt.GenerateFromPassword([]byte(pass), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	id, err = st.CrearCuenta(store.Cuenta{Usuario: usuario, Hash: string(h), Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	token, err = auth.Nuevo("", st).NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	return id, token
}

// aceptEjecutar runs "maku cuenta <args>" with the password on stdin.
func aceptEjecutar(args []string, pass string) (error, string) {
	var stderr bytes.Buffer
	err := cuenta(args, strings.NewReader(pass), &stderr)
	return err, stderr.String()
}

func TestCuentaClaveCambiaContrasena(t *testing.T) {
	cfg, db := aceptEntorno(t)
	_, token := aceptSembrar(t, db, "u1", "claveantigua")

	// Error cases: they change neither the password nor the sessions.
	errores := []struct {
		nombre, usuario, pass string
	}{
		{"nonexistent user", "noexiste", "nuevaclave1\n"},
		{"7 characters", "u1", "corta12\n"},
		{"empty", "u1", "\n"},
	}
	for _, c := range errores {
		err, msg := aceptEjecutar([]string{"clave", c.usuario, "--stdin", "--config", cfg}, c.pass)
		if err == nil {
			t.Errorf("%s: expected an error", c.nombre)
		}
		if err != nil && strings.TrimSpace(err.Error()) == "" && strings.TrimSpace(msg) == "" {
			t.Errorf("%s: the error must carry a message", c.nombre)
		}
	}
	st := aceptAbrir(t, db)
	a := auth.Nuevo("", st)
	if _, ok := a.VerificarCuenta("u1", "claveantigua"); !ok {
		t.Error("after the errors the old password should still work")
	}
	if !a.Valida(token) {
		t.Error("after the errors the session should still be valid")
	}
	st.Cerrar()

	// Happy path.
	if err, msg := aceptEjecutar([]string{"clave", "u1", "--stdin", "--config", cfg}, "nuevaclave1\n"); err != nil {
		t.Fatalf("unexpected error: %v (stderr: %s)", err, msg)
	}
	st = aceptAbrir(t, db)
	a = auth.Nuevo("", st)
	if _, ok := a.VerificarCuenta("u1", "nuevaclave1"); !ok {
		t.Error("u1 must log in with the new password")
	}
	if _, ok := a.VerificarCuenta("u1", "claveantigua"); ok {
		t.Error("u1 must not log in with the old password")
	}
	if a.Valida(token) {
		t.Error("the open session must be closed")
	}
}

func TestCuentaCrearYErrores(t *testing.T) {
	cfg, db := aceptEntorno(t)
	args := func(extra ...string) []string {
		return append(append([]string{"crear"}, extra...), "--stdin", "--config", cfg)
	}

	if err, msg := aceptEjecutar(args("usu2"), "clavebuena\n"); err != nil {
		t.Fatalf("create u2: %v (stderr: %s)", err, msg)
	}
	if err, msg := aceptEjecutar(args("usu3", "--admin"), "clavebuena\n"); err != nil {
		t.Fatalf("create u3 --admin: %v (stderr: %s)", err, msg)
	}

	st := aceptAbrir(t, db)
	a := auth.Nuevo("", st)
	u2, ok := a.VerificarCuenta("usu2", "clavebuena")
	if !ok {
		t.Fatal("u2 must be able to log in with clavebuena")
	}
	if u2.Rol == "admin" || u2.Administrar {
		t.Errorf("u2 must not be admin: %+v", u2)
	}
	u3, hay, err := st.CuentaPorUsuario("usu3")
	if err != nil || !hay {
		t.Fatalf("u3 must exist (found=%v, err=%v)", hay, err)
	}
	if u3.Rol != "admin" || !u3.Administrar {
		t.Errorf("u3 must be admin: %+v", u3)
	}
	antes, _ := st.ListarCuentas()
	st.Cerrar()

	// Error cases: they neither create nor modify accounts.
	errores := []struct {
		nombre, usuario, pass string
	}{
		{"duplicate user", "usu2", "otraclave99\n"},
		{"7 characters", "usu4", "corta12\n"},
	}
	for _, c := range errores {
		if err, _ := aceptEjecutar(args(c.usuario), c.pass); err == nil {
			t.Errorf("%s: expected an error", c.nombre)
		}
	}
	st = aceptAbrir(t, db)
	despues, _ := st.ListarCuentas()
	if len(despues) != len(antes) {
		t.Errorf("accounts went from %d to %d", len(antes), len(despues))
	}
	if _, hay, _ := st.CuentaPorUsuario("usu4"); hay {
		t.Error("u4 must not exist")
	}
	if _, ok := auth.Nuevo("", st).VerificarCuenta("usu2", "clavebuena"); !ok {
		t.Error("u2 must keep its password")
	}
}
