package auth

import (
	"testing"
)

// entornoPerfiles creates two accounts with one profile each (plus an extra one in A)
// and a session for A. It returns the token and the ids.
func entornoPerfiles(t *testing.T) (a *Auth, token string, propio, propio2, ajeno int64) {
	t.Helper()
	a, st := aceptAuth(t, "")
	ca := aceptCuenta(t, st, "ana", "x", true)
	cb := aceptCuenta(t, st, "beto", "x", true)
	var err error
	if propio, err = st.CrearPerfil(ca.ID, "Ana uno", "#111111"); err != nil {
		t.Fatal(err)
	}
	if propio2, err = st.CrearPerfil(ca.ID, "Ana dos", "#222222"); err != nil {
		t.Fatal(err)
	}
	if ajeno, err = st.CrearPerfil(cb.ID, "Beto uno", "#333333"); err != nil {
		t.Fatal(err)
	}
	token, err = a.NuevaSesionDe(ca.ID)
	if err != nil {
		t.Fatal(err)
	}
	return a, token, propio, propio2, ajeno
}

func TestFijarPerfilPropio(t *testing.T) {
	a, token, propio, _, _ := entornoPerfiles(t)
	if err := a.FijarPerfil(token, propio); err != nil {
		t.Fatalf("FijarPerfil: %v", err)
	}
	_, perfil, ok := a.Sesion(token)
	if !ok || perfil != propio {
		t.Errorf("Sesion profile = %d, %v; want %d", perfil, ok, propio)
	}
}

func TestFijarPerfilRechazado(t *testing.T) {
	a, token, propio, propio2, ajeno := entornoPerfiles(t)
	if err := a.FijarPerfil(token, propio); err != nil {
		t.Fatal(err)
	}
	casos := []struct {
		nombre string
		id     int64
	}{
		{"from another account", ajeno},
		{"nonexistent", 987654},
	}
	_ = propio2
	for _, c := range casos {
		if err := a.FijarPerfil(token, c.id); err == nil {
			t.Errorf("%s: expected an error", c.nombre)
		}
		if _, perfil, ok := a.Sesion(token); !ok || perfil != propio {
			t.Errorf("%s: active profile = %d, %v; want %d", c.nombre, perfil, ok, propio)
		}
	}
}
