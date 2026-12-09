package auth

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

func aceptHash(t *testing.T, clave string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(clave), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

// aceptAuth creates an empty store and an Auth with the configured hash (may be "").
func aceptAuth(t *testing.T, hash string) (*Auth, *store.Store) {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	return Nuevo(hash, st), st
}

func aceptCuenta(t *testing.T, st *store.Store, usuario, clave string, activa bool) store.Cuenta {
	t.Helper()
	c := store.Cuenta{Usuario: usuario, Hash: aceptHash(t, clave), Rol: "usuario", Solicitar: true, Activa: activa, Creada: 1700000000}
	id, err := st.CrearCuenta(c)
	if err != nil {
		t.Fatal(err)
	}
	got, hay, err := st.CuentaPorID(id)
	if err != nil || !hay {
		t.Fatalf("CuentaPorID: %v, %v", hay, err)
	}
	return got
}

func TestSembrarAdmin(t *testing.T) {
	hash := aceptHash(t, "secreta")
	a, st := aceptAuth(t, hash)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	cuentas, err := st.ListarCuentas()
	if err != nil || len(cuentas) != 1 {
		t.Fatalf("accounts = %+v, %v; want 1", cuentas, err)
	}
	c := cuentas[0]
	if c.Usuario != "admin" || c.Rol != "admin" || !c.Activa || !c.Administrar || !c.Solicitar || !c.AutoAprobar || c.Hash != hash {
		t.Errorf("wrong seeded account: %+v", c)
	}
	if got, ok := a.VerificarCuenta("admin", "secreta"); !ok || got != c {
		t.Errorf("VerificarCuenta = %+v, %v", got, ok)
	}
	p1, hay1, err := st.PrimerPerfilDe(c.ID)
	if err != nil || !hay1 {
		t.Fatalf("PrimerPerfilDe: %v, %v", hay1, err)
	}
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	cuentas2, _ := st.ListarCuentas()
	p2, hay2, _ := st.PrimerPerfilDe(c.ID)
	if !reflect.DeepEqual(cuentas, cuentas2) || !hay2 || p1 != p2 {
		t.Errorf("the second seeding changed something: %+v, profile %d -> %d", cuentas2, p1, p2)
	}
}

func TestSembrarConservaProgresoYLista(t *testing.T) {
	a, st := aceptAuth(t, aceptHash(t, "secreta"))
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	admin, _, err := st.CuentaPorUsuario("admin")
	if err != nil {
		t.Fatal(err)
	}
	perfiles, err := st.PerfilesDe(admin.ID)
	if err != nil || len(perfiles) == 0 {
		t.Fatalf("admin profiles: %v, %v", perfiles, err)
	}
	perfil := perfiles[0].ID
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movies", Root: "/m"})
	var titulos, ficheros []int64
	for _, n := range []string{"Uno", "Dos"} {
		ti, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: n, Year: 2020})
		if err != nil {
			t.Fatal(err)
		}
		f, err := st.InsertarFile(store.File{TitleID: ti, Path: "/m/" + n + ".mkv"})
		if err != nil {
			t.Fatal(err)
		}
		titulos, ficheros = append(titulos, ti), append(ficheros, f)
		if err := st.GuardarProgreso(perfil, f, 30, 1000); err != nil {
			t.Fatal(err)
		}
		if err := st.FijarLista(perfil, ti, true); err != nil {
			t.Fatal(err)
		}
	}
	listaAntes, err := st.IDsLista(perfil)
	if err != nil || len(listaAntes) != 2 {
		t.Fatalf("previous list = %v, %v", listaAntes, err)
	}
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	for _, f := range ficheros {
		if pos, _, ok, err := st.ProgresoDe(perfil, f); err != nil || !ok || pos != 30 {
			t.Errorf("progress of file %d: %v, %v, %v", f, pos, ok, err)
		}
	}
	listaDespues, err := st.IDsLista(perfil)
	if err != nil || !reflect.DeepEqual(listaAntes, listaDespues) {
		t.Errorf("Mi lista %v -> %v (%v)", listaAntes, listaDespues, err)
	}
	_ = titulos

	// With an existing account, Sembrar neither creates nor modifies anything.
	a2, st2 := aceptAuth(t, aceptHash(t, "secreta"))
	aceptCuenta(t, st2, "ana", "x", true)
	antes, _ := st2.ListarCuentas()
	if err := a2.Sembrar(); err != nil {
		t.Fatal(err)
	}
	despues, _ := st2.ListarCuentas()
	if !reflect.DeepEqual(antes, despues) {
		t.Errorf("cuentas %+v -> %+v", antes, despues)
	}
}

func TestVerificarCuenta(t *testing.T) {
	a, st := aceptAuth(t, "")
	activa := aceptCuenta(t, st, "ana", "clave-ok", true)
	aceptCuenta(t, st, "beto", "clave-ok", false)
	casos := []struct {
		nombre, usuario, clave string
		quiere                 bool
	}{
		{"nonexistent", "nadie", "clave-ok", false},
		{"wrong password", "ana", "mala", false},
		{"deactivated", "beto", "clave-ok", false},
		{"correct", "ana", "clave-ok", true},
	}
	for _, c := range casos {
		got, ok := a.VerificarCuenta(c.usuario, c.clave)
		if ok != c.quiere {
			t.Errorf("%s: ok = %v", c.nombre, ok)
		}
		if c.quiere && got != activa {
			t.Errorf("%s: account = %+v, want %+v", c.nombre, got, activa)
		}
	}
}

func TestVerificarCuentaGastaBcrypt(t *testing.T) {
	a, st := aceptAuth(t, "")
	aceptCuenta(t, st, "ana", "clave-ok", true)
	media := func(usuario string) time.Duration {
		inicio := time.Now()
		for i := 0; i < 5; i++ {
			a.VerificarCuenta(usuario, "mala")
		}
		return time.Since(inicio) / 5
	}
	a.VerificarCuenta("nadie", "mala") // warms up the lazy decoy hash
	inexistente, existente := media("nadie"), media("ana")
	if inexistente < existente/2 {
		t.Errorf("nonexistent user takes %v and existing %v", inexistente, existente)
	}
}

func TestSesionDeCuenta(t *testing.T) {
	a, st := aceptAuth(t, "")
	c := aceptCuenta(t, st, "ana", "x", true)
	token, err := a.NuevaSesionDe(c.ID)
	if err != nil || token == "" {
		t.Fatalf("NuevaSesionDe = %q, %v", token, err)
	}
	got, perfil, ok := a.Sesion(token)
	if !ok || got != c || perfil != 0 {
		t.Errorf("Sesion = %+v, %d, %v; want %+v, 0, true", got, perfil, ok, c)
	}
	for _, tk := range []string{token, "", "unknown"} {
		_, _, ok := a.Sesion(tk)
		if a.Valida(tk) != ok {
			t.Errorf("Valida(%q) != ok", tk)
		}
		if tk != token && ok {
			t.Errorf("Sesion(%q) should be false", tk)
		}
	}
}

func TestSesionInvalidaAlDesactivarOBorrar(t *testing.T) {
	a, st := aceptAuth(t, "")
	for _, accion := range []string{"deactivate", "delete"} {
		c := aceptCuenta(t, st, accion, "x", true)
		token, err := a.NuevaSesionDe(c.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !a.Valida(token) {
			t.Fatalf("%s: the session should be valid beforehand", accion)
		}
		if accion == "deactivate" {
			c.Activa = false
			err = st.ActualizarCuenta(c)
		} else {
			err = st.BorrarCuenta(c.ID)
		}
		if err != nil {
			t.Fatal(err)
		}
		if _, _, ok := a.Sesion(token); ok {
			t.Errorf("%s: Sesion ok = true", accion)
		}
		if a.Valida(token) {
			t.Errorf("%s: Valida = true", accion)
		}
	}
}

func TestNuevaSesionAdmin(t *testing.T) {
	for nombre, hash := range map[string]string{"with hash": aceptHash(t, "secreta"), "without hash": ""} {
		a, st := aceptAuth(t, hash)
		token, _, err := a.NuevaSesion()
		if err != nil || token == "" {
			t.Fatalf("%s: NuevaSesion = %q, %v", nombre, token, err)
		}
		c, perfil, ok := a.Sesion(token)
		if !ok || c.Usuario != "admin" || perfil == 0 {
			t.Fatalf("%s: Sesion = %+v, %d, %v", nombre, c, perfil, ok)
		}
		primero, hay, err := st.PrimerPerfilDe(c.ID)
		if err != nil || !hay || primero != perfil {
			t.Errorf("%s: first profile = %d, %v, %v; session with %d", nombre, primero, hay, err, perfil)
		}
		if hash == "" {
			if _, err := bcrypt.Cost([]byte(c.Hash)); err != nil {
				t.Errorf("%s: the admin hash is not bcrypt: %v", nombre, err)
			}
		}
	}
}

func TestCerrarSesionesDe(t *testing.T) {
	a, st := aceptAuth(t, "")
	ca := aceptCuenta(t, st, "a", "x", true)
	cb := aceptCuenta(t, st, "b", "x", true)
	var deA []string
	for i := 0; i < 2; i++ {
		tk, err := a.NuevaSesionDe(ca.ID)
		if err != nil {
			t.Fatal(err)
		}
		deA = append(deA, tk)
	}
	tb, err := a.NuevaSesionDe(cb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.CerrarSesionesDe(ca.ID); err != nil {
		t.Fatal(err)
	}
	for _, tk := range deA {
		if a.Valida(tk) {
			t.Error("a session of A is still valid")
		}
	}
	if !a.Valida(tb) {
		t.Error("B's session should still be valid")
	}
}
