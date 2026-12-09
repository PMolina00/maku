package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

func TestPostScan(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	llamadas := 0
	montar := func(pedir func()) (*httptest.Server, *http.Client) {
		srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Auth: auth.Nuevo(string(h), st), PedirEscaneo: pedir}))
		t.Cleanup(srv.Close)
		return srv, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	srv, c := montar(func() { llamadas++ })

	r, _ := c.Post(srv.URL+"/api/scan", "application/json", nil)
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" || llamadas != 0 {
		t.Fatalf("without a session: %d -> %q (%d calls)", r.StatusCode, r.Header.Get("Location"), llamadas)
	}
	ck := entrar(t, c, srv, "secreto").Cookies()[0]
	r, _ = conCookie(c, srv.URL, ck)
	cuerpo, _ := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusAccepted || string(cuerpo) != `{"estado":"en cola"}` || llamadas != 1 {
		t.Fatalf("with a session: %d %q (%d calls)", r.StatusCode, cuerpo, llamadas)
	}

	srv2, c2 := montar(nil)
	ck2 := entrar(t, c2, srv2, "secreto").Cookies()[0]
	if r, _ := conCookie(c2, srv2.URL, ck2); r.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("without a scanner: %d", r.StatusCode)
	}
}

func TestScanConToken(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	const tok = "0123456789abcdef0123"
	llamadas := 0
	montar := func(token string) (*httptest.Server, *http.Client) {
		srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
			Auth: auth.Nuevo(string(h), st), PedirEscaneo: func() { llamadas++ }, TokenEscaneo: token}))
		t.Cleanup(srv.Close)
		return srv, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	hacer := func(c *http.Client, metodo, url string, cab ...string) int {
		req, _ := http.NewRequest(metodo, url, strings.NewReader(`{"eventType":"Download"}`))
		for i := 0; i+1 < len(cab); i += 2 {
			req.Header.Set(cab[i], cab[i+1])
		}
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	srv, c := montar(tok)
	if s := hacer(c, "POST", srv.URL+"/api/scan", "X-Maku-Token", tok); s != 202 || llamadas != 1 {
		t.Fatalf("token in header: %d (%d calls)", s, llamadas)
	}
	if s := hacer(c, "POST", srv.URL+"/api/scan", "Authorization", "Bearer "+tok); s != 202 || llamadas != 2 {
		t.Fatalf("Bearer token: %d (%d calls)", s, llamadas)
	}
	for _, s := range []int{
		hacer(c, "POST", srv.URL+"/api/scan", "X-Maku-Token", "otro-token-distinto"),
		hacer(c, "POST", srv.URL+"/api/scan"),
		hacer(c, "POST", srv.URL+"/api/scan?token="+tok),
	} {
		if s != 401 {
			t.Fatalf("bad/missing/query token: %d", s)
		}
	}
	if s := hacer(c, "GET", srv.URL+"/", "X-Maku-Token", tok); s != http.StatusSeeOther {
		t.Fatalf("the token must not open other routes: %d", s)
	}
	if llamadas != 2 {
		t.Fatalf("calls = %d", llamadas)
	}
	srv2, c2 := montar("")
	if s := hacer(c2, "POST", srv2.URL+"/api/scan", "X-Maku-Token", tok); s != http.StatusSeeOther {
		t.Fatalf("without a configured token: %d", s)
	}
}

// conCookie does POST /api/scan with the given session cookie.
func conCookie(c *http.Client, base string, ck *http.Cookie) (*http.Response, error) {
	req, _ := http.NewRequest("POST", base+"/api/scan", nil)
	req.AddCookie(ck)
	return c.Do(req)
}

// POST /api/scan with a session requires the administrar permission and the same origin.
func TestPostScanExigeAdministrarYOrigen(t *testing.T) {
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
	sofi, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	admin, ok, err := st.CuentaPorUsuario("admin")
	if err != nil || !ok {
		t.Fatalf("admin: %v %v", ok, err)
	}
	llamadas := 0
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: a, Store: st, PedirEscaneo: func() { llamadas++ }}))
	t.Cleanup(srv.Close)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	pedir := func(cuenta int64, origen string) int {
		t.Helper()
		tok, err := a.NuevaSesionDe(cuenta)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := http.NewRequest("POST", srv.URL+"/api/scan", nil)
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: tok})
		if origen != "" {
			req.Header.Set("Origin", origen)
		}
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if s := pedir(sofi, ""); s != http.StatusForbidden || llamadas != 0 {
		t.Errorf("sofi: %d (%d calls), want 403 without a scan", s, llamadas)
	}
	if s := pedir(admin.ID, "http://otro.example"); s != http.StatusForbidden || llamadas != 0 {
		t.Errorf("admin from another origin: %d (%d calls), want 403 without a scan", s, llamadas)
	}
	if s := pedir(admin.ID, srv.URL); s != http.StatusAccepted || llamadas != 1 {
		t.Errorf("admin: %d (%d calls), want 202 and a scan", s, llamadas)
	}
}
