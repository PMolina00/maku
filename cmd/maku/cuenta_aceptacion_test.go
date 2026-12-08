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

// aceptEntorno prepara un directorio de datos con configuración y base, y
// devuelve la ruta de la configuración y la de la base.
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

// aceptAbrir abre la base y la cierra al terminar el test.
func aceptAbrir(t *testing.T, dbPath string) *store.Store {
	t.Helper()
	st, err := store.Abrir(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	return st
}

// aceptSembrar crea una cuenta con la contraseña dada y devuelve su id.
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

// aceptEjecutar lanza «maku cuenta <args>» con la contraseña por stdin.
func aceptEjecutar(args []string, pass string) (error, string) {
	var stderr bytes.Buffer
	err := cuenta(args, strings.NewReader(pass), &stderr)
	return err, stderr.String()
}

// CA-1
func TestAceptacionCuentaClave(t *testing.T) {
	cfg, db := aceptEntorno(t)
	_, token := aceptSembrar(t, db, "u1", "claveantigua")

	// Casos de error: no cambian contraseña ni sesiones.
	errores := []struct {
		nombre, usuario, pass string
	}{
		{"usuario inexistente", "noexiste", "nuevaclave1\n"},
		{"7 caracteres", "u1", "corta12\n"},
		{"vacía", "u1", "\n"},
	}
	for _, c := range errores {
		err, msg := aceptEjecutar([]string{"clave", c.usuario, "--stdin", "--config", cfg}, c.pass)
		if err == nil {
			t.Errorf("CA-1 %s: debía dar error", c.nombre)
		}
		if err != nil && strings.TrimSpace(err.Error()) == "" && strings.TrimSpace(msg) == "" {
			t.Errorf("CA-1 %s: el error debe llevar mensaje", c.nombre)
		}
	}
	st := aceptAbrir(t, db)
	a := auth.Nuevo("", st)
	if _, ok := a.VerificarCuenta("u1", "claveantigua"); !ok {
		t.Error("CA-1: tras los errores la contraseña anterior debía seguir valiendo")
	}
	if !a.Valida(token) {
		t.Error("CA-1: tras los errores la sesión debía seguir válida")
	}
	st.Cerrar()

	// Caso feliz.
	if err, msg := aceptEjecutar([]string{"clave", "u1", "--stdin", "--config", cfg}, "nuevaclave1\n"); err != nil {
		t.Fatalf("CA-1: error inesperado: %v (stderr: %s)", err, msg)
	}
	st = aceptAbrir(t, db)
	a = auth.Nuevo("", st)
	if _, ok := a.VerificarCuenta("u1", "nuevaclave1"); !ok {
		t.Error("CA-1: u1 debe entrar con la contraseña nueva")
	}
	if _, ok := a.VerificarCuenta("u1", "claveantigua"); ok {
		t.Error("CA-1: u1 no debe entrar con la contraseña anterior")
	}
	if a.Valida(token) {
		t.Error("CA-1: la sesión abierta debe quedar cerrada")
	}
}

// CA-2
func TestAceptacionCuentaCrear(t *testing.T) {
	cfg, db := aceptEntorno(t)
	args := func(extra ...string) []string {
		return append(append([]string{"crear"}, extra...), "--stdin", "--config", cfg)
	}

	if err, msg := aceptEjecutar(args("usu2"), "clavebuena\n"); err != nil {
		t.Fatalf("CA-2: crear u2: %v (stderr: %s)", err, msg)
	}
	if err, msg := aceptEjecutar(args("usu3", "--admin"), "clavebuena\n"); err != nil {
		t.Fatalf("CA-2: crear u3 --admin: %v (stderr: %s)", err, msg)
	}

	st := aceptAbrir(t, db)
	a := auth.Nuevo("", st)
	u2, ok := a.VerificarCuenta("usu2", "clavebuena")
	if !ok {
		t.Fatal("CA-2: u2 debe poder iniciar sesión con clavebuena")
	}
	if u2.Rol == "admin" || u2.Administrar {
		t.Errorf("CA-2: u2 no debe ser admin: %+v", u2)
	}
	u3, hay, err := st.CuentaPorUsuario("usu3")
	if err != nil || !hay {
		t.Fatalf("CA-2: u3 debe existir (hay=%v, err=%v)", hay, err)
	}
	if u3.Rol != "admin" || !u3.Administrar {
		t.Errorf("CA-2: u3 debe ser admin: %+v", u3)
	}
	antes, _ := st.ListarCuentas()
	st.Cerrar()

	// Casos de error: no crean ni modifican cuentas.
	errores := []struct {
		nombre, usuario, pass string
	}{
		{"usuario repetido", "usu2", "otraclave99\n"},
		{"7 caracteres", "usu4", "corta12\n"},
	}
	for _, c := range errores {
		if err, _ := aceptEjecutar(args(c.usuario), c.pass); err == nil {
			t.Errorf("CA-2 %s: debía dar error", c.nombre)
		}
	}
	st = aceptAbrir(t, db)
	despues, _ := st.ListarCuentas()
	if len(despues) != len(antes) {
		t.Errorf("CA-2: las cuentas pasaron de %d a %d", len(antes), len(despues))
	}
	if _, hay, _ := st.CuentaPorUsuario("usu4"); hay {
		t.Error("CA-2: u4 no debe existir")
	}
	if _, ok := auth.Nuevo("", st).VerificarCuenta("usu2", "clavebuena"); !ok {
		t.Error("CA-2: u2 debe conservar su contraseña")
	}
}
