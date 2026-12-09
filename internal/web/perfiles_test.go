package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// estadoElegir does POST /perfiles/elegir with the given `perfil` value, from
// the same origin and with a valid session, and returns the HTTP status.
func estadoElegir(t *testing.T, perfil string) int {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/perfiles.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	a := auth.Nuevo("", st)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	token, err := a.NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)

	req, _ := http.NewRequest("POST", srv.URL+"/perfiles/elegir", strings.NewReader(url.Values{"perfil": {perfil}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

// POST /perfiles/elegir with a non-numeric `perfil` gives 400 and with a nonexistent one 403.
func TestElegirPerfilErrores(t *testing.T) {
	casos := []struct {
		perfil string
		estado int
	}{
		{"abc", http.StatusBadRequest},
		{"987654", http.StatusForbidden},
	}
	for _, c := range casos {
		if got := estadoElegir(t, c.perfil); got != c.estado {
			t.Errorf("profile %q: status %d, want %d", c.perfil, got, c.estado)
		}
	}
}
