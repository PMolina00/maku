package web

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// fijarSiUnico sets the profile only if the account has exactly one.
func TestFijarSiUnico(t *testing.T) {
	for _, extra := range []int{0, 1} {
		st, err := store.Abrir(filepath.Join(t.TempDir(), "fu.db"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { st.Cerrar() })
		a := auth.Nuevo("", st)
		id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
		if err != nil {
			t.Fatal(err)
		}
		if extra == 1 {
			if _, err := st.CrearPerfil(id, "Otro", "#33aa55"); err != nil {
				t.Fatal(err)
			}
		}
		token, err := a.NuevaSesionDe(id)
		if err != nil {
			t.Fatal(err)
		}
		ps, activo := fijarSiUnico(a, token, id, 0)
		_, enSesion, _ := a.Sesion(token)
		if (activo != 0) != (extra == 0) || enSesion != activo {
			t.Errorf("extra=%d: profiles=%d active=%d session=%d", extra, len(ps), activo, enSesion)
		}
	}
}

// The /perfiles/* and /api/* routes are served without an active profile; the rest redirect.
func TestExigirSesionRutasSinPerfil(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "ps.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	a := auth.Nuevo("", st)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearPerfil(id, "Otro", "#33aa55"); err != nil {
		t.Fatal(err)
	}
	token, err := a.NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	h := exigirSesion(a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for ruta, redirige := range map[string]bool{"/perfiles/elegir": false, "/api/x": false, "/otra": true} {
		req := httptest.NewRequest("GET", ruta, nil)
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if got := w.Header().Get("Location") == "/perfiles"; got != redirige {
			t.Errorf("%s: redirects=%t, want %t", ruta, got, redirige)
		}
	}
}
