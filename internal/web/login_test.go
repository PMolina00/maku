package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// clienteLogin devuelve un servidor con auth real y un cliente que no sigue redirecciones.
func clienteLogin(t *testing.T) (*httptest.Server, *http.Client) {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a}))
	t.Cleanup(srv.Close)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return srv, c
}

func entrar(t *testing.T, c *http.Client, srv *httptest.Server, clave string) *http.Response {
	t.Helper()
	r, err := c.PostForm(srv.URL+"/login", url.Values{"usuario": {"admin"}, "clave": {clave}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r
}

func TestLoginCorrectoDaCookieConFlags(t *testing.T) {
	srv, c := clienteLogin(t)
	r := entrar(t, c, srv, "secreto")
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/" {
		t.Fatalf("obtenido %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
	ck := r.Cookies()
	if len(ck) != 1 || !ck[0].HttpOnly || ck[0].SameSite != http.SameSiteLaxMode || ck[0].Path != "/" || ck[0].MaxAge != 30*24*3600 || ck[0].Secure {
		t.Fatalf("cookie con flags incorrectos: %+v", ck)
	}
}

func TestLoginIncorrecto401(t *testing.T) {
	srv, c := clienteLogin(t)
	if r := entrar(t, c, srv, "mala"); r.StatusCode != http.StatusUnauthorized || len(r.Cookies()) != 0 {
		t.Fatalf("obtenido %d con %d cookies", r.StatusCode, len(r.Cookies()))
	}
}

func TestRutaProtegidaRedirigeYPermiteConSesion(t *testing.T) {
	srv, c := clienteLogin(t)
	r, _ := c.Get(srv.URL + "/biblioteca")
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Fatalf("sin sesión: %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
	for _, p := range []string{"/healthz", "/login"} {
		if r, _ := c.Get(srv.URL + p); r.StatusCode != 200 {
			t.Fatalf("%s debe ser público, obtenido %d", p, r.StatusCode)
		}
	}
	ck := entrar(t, c, srv, "secreto").Cookies()[0]
	req, _ := http.NewRequest("GET", srv.URL+"/biblioteca", nil)
	req.AddCookie(ck)
	if r, _ := c.Do(req); r.StatusCode != http.StatusNotFound { // pasa el middleware; la ruta no existe aún
		t.Fatalf("con sesión: %d", r.StatusCode)
	}
}

func TestLogoutInvalidaSesion(t *testing.T) {
	srv, c := clienteLogin(t)
	ck := entrar(t, c, srv, "secreto").Cookies()[0]
	req, _ := http.NewRequest("POST", srv.URL+"/logout", strings.NewReader(""))
	req.AddCookie(ck)
	r, _ := c.Do(req)
	if r.StatusCode != http.StatusSeeOther || len(r.Cookies()) != 1 || r.Cookies()[0].MaxAge >= 0 {
		t.Fatalf("logout: %d %+v", r.StatusCode, r.Cookies())
	}
	req, _ = http.NewRequest("GET", srv.URL+"/biblioteca", nil)
	req.AddCookie(ck)
	if r, _ := c.Do(req); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("la sesión cerrada debe redirigir, obtenido %d", r.StatusCode)
	}
}

// Un token que no corresponde a ninguna sesión no llega al manejador protegido.
func TestExigirSesionTokenDesconocido(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	llamado := false
	h := exigirSesion(auth.Nuevo("", st), http.HandlerFunc(func(http.ResponseWriter, *http.Request) { llamado = true }))
	req := httptest.NewRequest("GET", "/x", nil)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: "inventado"})
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if llamado || w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/login" {
		t.Fatalf("llamado=%t, %d -> %q", llamado, w.Code, w.Header().Get("Location"))
	}
}

func TestLoginLimitaIntentos429(t *testing.T) {
	srv, c := clienteLogin(t)
	for i := 0; i < 5; i++ {
		if r := entrar(t, c, srv, "mala"); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("intento %d: %d", i, r.StatusCode)
		}
	}
	if r := entrar(t, c, srv, "secreto"); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("obtenido %d, se esperaba 429", r.StatusCode)
	}
}
