package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// entornoP44 monta un store temporal con la cuenta "ana" con n perfiles y una
// sesión sin perfil activo. Devuelve el servidor, el auth, el token y los perfiles.
func entornoP44(t *testing.T, n int) (*httptest.Server, *auth.Auth, string, []store.Perfil) {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "p44.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	a := auth.Nuevo("", st)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := st.PerfilesDe(id)
	if err != nil {
		t.Fatal(err)
	}
	for len(ps) < n {
		if _, err := st.CrearPerfil(id, "Perfil"+strconv.Itoa(len(ps)+1), "#33aa55"); err != nil {
			t.Fatal(err)
		}
		if ps, err = st.PerfilesDe(id); err != nil {
			t.Fatal(err)
		}
	}
	token, err := a.NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)
	return srv, a, token, ps
}

func getP44(t *testing.T, srv *httptest.Server, ruta, token string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+ruta, nil)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r
}

func redirigeAPerfiles(r *http.Response) bool {
	return r.StatusCode >= 300 && r.StatusCode < 400 && r.Header.Get("Location") == "/perfiles"
}

// CA-1: con 2 perfiles y sin perfil activo, las páginas redirigen a /perfiles y las exentas no.
func TestP44CA1RedirigeSinPerfilActivo(t *testing.T) {
	srv, _, token, _ := entornoP44(t, 2)
	for _, ruta := range []string{"/", "/admin"} {
		if r := getP44(t, srv, ruta, token); !redirigeAPerfiles(r) {
			t.Errorf("%s: %d -> %q, esperaba redirección a /perfiles", ruta, r.StatusCode, r.Header.Get("Location"))
		}
	}
	for _, ruta := range []string{"/perfiles", "/logout", assets.URLCSS, "/healthz", "/file/1", "/api/x"} {
		if r := getP44(t, srv, ruta, token); redirigeAPerfiles(r) {
			t.Errorf("%s no debe redirigir a /perfiles", ruta)
		}
	}
}

// CA-2: con 1 perfil, GET / fija el perfil, responde 200 y no redirige después.
func TestP44CA2FijaPerfilUnico(t *testing.T) {
	srv, a, token, ps := entornoP44(t, 1)
	for i := 0; i < 2; i++ {
		if r := getP44(t, srv, "/", token); r.StatusCode != 200 {
			t.Fatalf("petición %d: %d -> %q", i+1, r.StatusCode, r.Header.Get("Location"))
		}
	}
	if _, perfil, ok := a.Sesion(token); !ok || perfil != ps[0].ID {
		t.Fatalf("perfil activo %d (ok=%t), esperaba %d", perfil, ok, ps[0].ID)
	}
}

// CA-3: perfilDe y ui.VisitanteDe con perfil activo; (0,false) sin él.
func TestP44CA3PerfilDeYVisitante(t *testing.T) {
	_, a, token, ps := entornoP44(t, 2)
	if err := a.FijarPerfil(token, ps[1].ID); err != nil {
		t.Fatal(err)
	}
	var id int64
	var hay bool
	var v ui.Visitante
	h := exigirSesion(a, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, hay = perfilDe(r)
		v = ui.VisitanteDe(r.Context())
	}))
	req := httptest.NewRequest("GET", "/x", nil)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	h.ServeHTTP(httptest.NewRecorder(), req)
	if id != ps[1].ID || !hay {
		t.Errorf("perfilDe = (%d, %t), esperaba (%d, true)", id, hay, ps[1].ID)
	}
	if v.Perfil != ps[1].Nombre || v.Color != ps[1].Color {
		t.Errorf("Visitante Perfil=%q Color=%q, esperaba %q y %q", v.Perfil, v.Color, ps[1].Nombre, ps[1].Color)
	}

	// Sin perfil activo y sin fijado automático (2 perfiles): (0, false).
	_, a2, token2, _ := entornoP44(t, 2)
	id, hay = 99, true
	h2 := exigirSesion(a2, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { id, hay = perfilDe(r) }))
	req = httptest.NewRequest("GET", "/api/x", nil)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token2})
	h2.ServeHTTP(httptest.NewRecorder(), req)
	if id != 0 || hay {
		t.Errorf("sin perfil: perfilDe = (%d, %t), esperaba (0, false)", id, hay)
	}
}

// CA-4: POST /login de admin deja el único perfil como activo y GET / da 200.
func TestP44CA4LoginAdminFijaPerfil(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "p44login.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.PostForm(srv.URL+"/login", url.Values{"usuario": {"admin"}, "clave": {"secreto"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	ck := r.Cookies()
	if len(ck) != 1 {
		t.Fatalf("login: %d cookies", len(ck))
	}
	admin, _, _ := st.CuentaPorUsuario("admin")
	ps, err := st.PerfilesDe(admin.ID)
	if err != nil || len(ps) != 1 {
		t.Fatalf("perfiles de admin: %v, err=%v", ps, err)
	}
	if _, perfil, ok := a.Sesion(ck[0].Value); !ok || perfil != ps[0].ID {
		t.Errorf("perfil activo tras login %d (ok=%t), esperaba %d", perfil, ok, ps[0].ID)
	}
	if r := getP44(t, srv, "/", ck[0].Value); r.StatusCode != 200 {
		t.Errorf("GET /: %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
}
