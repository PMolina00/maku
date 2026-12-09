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

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/ui"
)

const rutaVisitanteP32 = "/test/visitante"

// Protected route (under exigirSesion) that dumps the Visitante from the context.
func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET "+rutaVisitanteP32, func(w http.ResponseWriter, r *http.Request) {
			v := ui.VisitanteDe(r.Context())
			fmt.Fprintf(w, "usuario=%q perfil=%q color=%q adm=%t sol=%t cue=%t", v.Usuario, v.Perfil, v.Color, v.Administrar, v.Solicitar, v.Cuentas)
		})
	})
}

// exigirPermiso with admin, a non-admin with the checkbox and an account without the permission.
func TestAceptacionExigirPermiso(t *testing.T) {
	casos := []struct {
		nombre   string
		cuenta   store.Cuenta
		permiso  string
		estado   int
		ejecuta  bool
		paginaUI bool
	}{
		{"admin administrar", store.Cuenta{Usuario: "admin", Rol: "admin"}, "administrar", 200, true, false},
		{"admin solicitar", store.Cuenta{Usuario: "admin", Rol: "admin"}, "solicitar", 200, true, false},
		{"admin cuentas", store.Cuenta{Usuario: "admin", Rol: "admin"}, "cuentas", 200, true, false},
		{"casilla administrar", store.Cuenta{Usuario: "u", Rol: "usuario", Administrar: true}, "administrar", 200, true, false},
		{"casilla solicitar", store.Cuenta{Usuario: "u", Rol: "usuario", Solicitar: true}, "solicitar", 200, true, false},
		{"casilla administrar pide cuentas", store.Cuenta{Usuario: "u", Rol: "usuario", Administrar: true, Solicitar: true}, "cuentas", 403, false, true},
		{"sin casilla administrar", store.Cuenta{Usuario: "u", Rol: "usuario", Solicitar: true}, "administrar", 403, false, true},
		{"sin casilla solicitar", store.Cuenta{Usuario: "u", Rol: "usuario", Administrar: true}, "solicitar", 403, false, true},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			ejecutado := false
			h := exigirPermiso(c.permiso, func(w http.ResponseWriter, r *http.Request) {
				ejecutado = true
				w.WriteHeader(200)
			})
			w := httptest.NewRecorder()
			h(w, conCuenta(httptest.NewRequest("GET", "/", nil), c.cuenta, 0))
			if w.Code != c.estado || ejecutado != c.ejecuta {
				t.Fatalf("status %d (want %d), handler executed=%t (want %t)", w.Code, c.estado, ejecutado, c.ejecuta)
			}
			if c.paginaUI && !strings.Contains(w.Body.String(), "mk-error") {
				t.Errorf("the body is not the UI error page: %q", w.Body.String())
			}
		})
	}
}

// crearNoAdminP32 creates a non-admin account without checkboxes and returns its session cookie.
func crearNoAdminP32(t *testing.T, srv *httptest.Server, st *store.Store) *http.Cookie {
	t.Helper()
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"luis"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login of luis: %d with %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return r.Cookies()[0]
}

func estadoP32(t *testing.T, metodo, url string, ck *http.Cookie) int {
	t.Helper()
	req, _ := http.NewRequest(metodo, url, strings.NewReader(""))
	if metodo == "POST" {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.AddCookie(ck)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

// The five routes answer 403 to an account without the "administrar" checkbox and not to admin.
func TestAceptacionRutasAdministrar(t *testing.T) {
	var pedidos int
	srv, ckAdmin, st := entornoAdmin(t, &pedidos)
	peli, _, _, _ := sembrar(t, st)
	ckLuis := crearNoAdminP32(t, srv, st)
	rutas := []struct{ metodo, ruta string }{
		{"GET", "/admin"},
		{"POST", "/admin/escanear"},
		{"GET", "/api/admin/estado"},
		{"GET", fmt.Sprintf("/title/%d/identificar", peli)},
		{"POST", fmt.Sprintf("/title/%d/identificar", peli)},
	}
	for _, r := range rutas {
		if s := estadoP32(t, r.metodo, srv.URL+r.ruta, ckLuis); s != http.StatusForbidden {
			t.Errorf("%s %s without checkbox: %d, want 403", r.metodo, r.ruta, s)
		}
		if s := estadoP32(t, r.metodo, srv.URL+r.ruta, ckAdmin); s == http.StatusForbidden {
			t.Errorf("%s %s with admin: 403", r.metodo, r.ruta)
		}
	}
	if pedidos != 1 {
		t.Errorf("only admin's scan should have been requested: requested=%d", pedidos)
	}
}

// VisitanteDe inside a request with an admin session.
func TestAceptacionVisitanteAdmin(t *testing.T) {
	var pedidos int
	srv, ck, _ := entornoAdmin(t, &pedidos)
	_, cuerpo := pedir(t, srv.URL+rutaVisitanteP32, ck, "")
	// The Visitante carries the active profile's name and color: here only user and permissions are checked.
	if !strings.HasPrefix(cuerpo, `usuario="admin" perfil="`) || !strings.HasSuffix(cuerpo, ` adm=true sol=true cue=true`) {
		t.Errorf("visitor = %q", cuerpo)
	}
	if v := ui.VisitanteDe(httptest.NewRequest("GET", "/", nil).Context()); v != (ui.Visitante{}) {
		t.Errorf("without a visitor in the context it must be empty: %+v", v)
	}
	v := ui.Visitante{Usuario: "x", Administrar: true}
	if got := ui.VisitanteDe(ui.ConVisitante(httptest.NewRequest("GET", "/", nil).Context(), v)); got != v {
		t.Errorf("ConVisitante/VisitanteDe: %+v", got)
	}
}

// POST /api/scan with a token and no cookie keeps working.
func TestAceptacionScanSinSesion(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/s.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	const tok = "0123456789abcdef0123"
	llamadas := 0
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: auth.Nuevo(string(h), st), PedirEscaneo: func() { llamadas++ }, TokenEscaneo: tok,
		Admin: &AdminDeps{EstadoEscaneo: func() scan.Estado { return scan.Estado{} }}}))
	t.Cleanup(srv.Close)
	req, _ := http.NewRequest("POST", srv.URL+"/api/scan", strings.NewReader(`{"eventType":"Download"}`))
	req.Header.Set("X-Maku-Token", tok)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusAccepted || llamadas != 1 {
		t.Errorf("scan with token: %d (%d calls)", r.StatusCode, llamadas)
	}
}
