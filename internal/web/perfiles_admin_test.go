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

// Errores del store: 400, mensaje distinto en la página y sin cambios en el store.
func TestPerfilesAdminErroresMensaje(t *testing.T) {
	casos := []struct {
		nombre  string
		extra   int // perfiles añadidos al inicial "ana"
		ruta    string
		nombreF string
		mensaje string
	}{
		{"crear nombre vacío", 1, "/perfiles/crear", "", "Escribí un nombre"},
		{"editar nombre vacío", 1, "/perfiles/%d/editar", "", "Escribí un nombre"},
		{"crear nombre repetido", 1, "/perfiles/crear", "ana", "Ya tenés un perfil con ese nombre"},
		{"editar nombre repetido", 1, "/perfiles/%d/editar", "ana", "Ya tenés un perfil con ese nombre"},
		{"crear séptimo", 5, "/perfiles/crear", "Séptimo", "máximo de 6 perfiles"},
		{"borrar el único", 0, "/perfiles/%d/borrar", "", "tu único perfil"},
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
				t.Fatalf("estado %d, quería 400", r.StatusCode)
			}
			if !strings.Contains(string(b), c.mensaje) {
				t.Errorf("falta el mensaje %q en el HTML", c.mensaje)
			}
			despues, _ := st.PerfilesDe(cuenta)
			if fmt.Sprint(despues) != fmt.Sprint(antes) {
				t.Errorf("cambió el store: %v -> %v", antes, despues)
			}
		})
	}
}
