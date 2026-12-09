package web

import (
	"fmt"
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

// Store errors: 400, a distinct message on the page and no changes in the store.
func TestPerfilesAdminErroresMensaje(t *testing.T) {
	casos := []struct {
		nombre  string
		extra   int // profiles added to the initial "ana"
		ruta    string
		nombreF string
		mensaje string
	}{
		{"crear nombre vacío", 1, "/perfiles/crear", "", "Enter a name"},
		{"editar nombre vacío", 1, "/perfiles/%d/editar", "", "Enter a name"},
		{"crear nombre repetido", 1, "/perfiles/crear", "ana", "You already have a profile with that name"},
		{"editar nombre repetido", 1, "/perfiles/%d/editar", "ana", "You already have a profile with that name"},
		{"crear séptimo", 5, "/perfiles/crear", "Séptimo", "maximum of 6 profiles"},
		{"borrar el único", 0, "/perfiles/%d/borrar", "", "your only profile"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			st, err := store.Abrir(t.TempDir() + "/pa.db")
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { st.Cerrar() })
			a := auth.Nuevo("", st)
			cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
			if err != nil {
				t.Fatal(err)
			}
			tok, err := a.NuevaSesionDe(cuenta)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < c.extra; i++ {
				if _, err := st.CrearPerfil(cuenta, fmt.Sprintf("Extra%d", i), "#999999"); err != nil {
					t.Fatal(err)
				}
			}
			antes, _ := st.PerfilesDe(cuenta)
			ruta := c.ruta
			if strings.Contains(ruta, "%d") {
				ruta = fmt.Sprintf(ruta, antes[len(antes)-1].ID)
			}
			srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
				Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
			t.Cleanup(srv.Close)

			form := url.Values{"nombre": {c.nombreF}, "color": {"#010101"}}
			req, _ := http.NewRequest("POST", srv.URL+ruta, strings.NewReader(form.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.AddCookie(&http.Cookie{Name: cookieSesion, Value: tok})
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			b, _ := io.ReadAll(r.Body)
			if r.StatusCode != http.StatusBadRequest {
				t.Fatalf("status %d, want 400", r.StatusCode)
			}
			if !strings.Contains(string(b), c.mensaje) {
				t.Errorf("missing message %q in the HTML", c.mensaje)
			}
			despues, _ := st.PerfilesDe(cuenta)
			if fmt.Sprint(despues) != fmt.Sprint(antes) {
				t.Errorf("the store changed: %v -> %v", antes, despues)
			}
		})
	}
}
