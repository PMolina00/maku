package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

const rutaQuienP29 = "/test/quien"

// Protected route (registered via registrarRutas, hence under exigirSesion) that
// dumps what cuentaDe and perfilDe see.
func init() {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET "+rutaQuienP29, func(w http.ResponseWriter, r *http.Request) {
			c, okC := cuentaDe(r)
			p, okP := perfilDe(r)
			fmt.Fprintf(w, "usuario=%s cuenta=%t perfil=%d perfilok=%t", c.Usuario, okC, p, okP)
		})
	})
}

type entornoP29 struct {
	srv *httptest.Server
	cli *http.Client
	st  *store.Store
	a   *auth.Auth
}

func montarP29(t *testing.T) *entornoP29 {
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
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
	}))
	t.Cleanup(srv.Close)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &entornoP29{srv, cli, st, a}
}

func (e *entornoP29) login(t *testing.T, usuario, clave string) (*http.Response, string) {
	t.Helper()
	r, err := e.cli.PostForm(e.srv.URL+"/login", url.Values{"usuario": {usuario}, "clave": {clave}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r, string(b)
}

func (e *entornoP29) get(t *testing.T, ruta string, ck *http.Cookie) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+ruta, nil)
	if ck != nil {
		req.AddCookie(ck)
	}
	r, err := e.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r, string(b)
}

func (e *entornoP29) sesion(t *testing.T) *http.Cookie {
	t.Helper()
	r, _ := e.login(t, "admin", "secreto")
	if len(r.Cookies()) != 1 {
		t.Fatalf("admin login: %d with %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return r.Cookies()[0]
}

func hashTokenP29(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

func esRedirigeALogin(r *http.Response) bool {
	return r.StatusCode >= 300 && r.StatusCode <= 399 && strings.HasPrefix(r.Header.Get("Location"), "/login")
}

// Admin login with the seeded password redirects, sets a cookie and the protected route answers 200.
func TestAceptacionLoginAdmin(t *testing.T) {
	e := montarP29(t)
	r, _ := e.login(t, "admin", "secreto")
	if r.StatusCode < 300 || r.StatusCode > 399 || r.Header.Get("Location") != "/" {
		t.Fatalf("got %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
	if len(r.Cookies()) != 1 {
		t.Fatalf("want a session cookie, got %d", len(r.Cookies()))
	}
	if r2, _ := e.get(t, rutaQuienP29, r.Cookies()[0]); r2.StatusCode != http.StatusOK {
		t.Fatalf("protected route with a session: %d", r2.StatusCode)
	}
}

// GET /login shows the username and password fields.
func TestAceptacionFormularioLogin(t *testing.T) {
	e := montarP29(t)
	r, cuerpo := e.get(t, "/login", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("got %d", r.StatusCode)
	}
	for _, campo := range []string{"usuario", "clave"} {
		if !strings.Contains(cuerpo, `name="`+campo+`"`) {
			t.Errorf("missing field %q in the form", campo)
		}
	}
}

// Three 401 cases with an identical message and no cookie.
func TestAceptacionLogin401Generico(t *testing.T) {
	e := montarP29(t)
	h, _ := bcrypt.GenerateFromPassword([]byte("otra"), bcrypt.MinCost)
	id, err := e.st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Activa: true, Creada: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := e.st.CuentaPorID(id)
	if err != nil {
		t.Fatal(err)
	}
	c.Activa = false
	if err := e.st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	casos := []struct{ nombre, usuario, clave string }{
		{"inexistente", "nadie", "secreto"},
		{"clave incorrecta", "admin", "mala"},
		{"cuenta desactivada", "luis", "otra"},
	}
	var primero string
	for i, cs := range casos {
		r, cuerpo := e.login(t, cs.usuario, cs.clave)
		if r.StatusCode != http.StatusUnauthorized || len(r.Cookies()) != 0 {
			t.Fatalf("%s: %d with %d cookies", cs.nombre, r.StatusCode, len(r.Cookies()))
		}
		if i == 0 {
			primero = cuerpo
		} else if cuerpo != primero {
			t.Errorf("%s: message differs from the first case", cs.nombre)
		}
	}
}

// The sixth attempt within a minute from the same IP answers 429.
func TestAceptacionLimite429(t *testing.T) {
	e := montarP29(t)
	for i := 0; i < 5; i++ {
		if r, _ := e.login(t, "admin", "mala"); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d: %d", i+1, r.StatusCode)
		}
	}
	if r, _ := e.login(t, "admin", "secreto"); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("sixth attempt: %d, want 429", r.StatusCode)
	}
}

// cuentaDe and perfilDe inside a protected handler; cuentaDe without a session gives ok=false.
func TestAceptacionCuentaYPerfil(t *testing.T) {
	e := montarP29(t)
	if _, ok := cuentaDe(httptest.NewRequest("GET", "/", nil)); ok {
		t.Error("without a session cuentaDe must give ok=false")
	}
	ck := e.sesion(t)
	_, cuerpo := e.get(t, rutaQuienP29, ck)
	// Logging in with a single-profile account sets the profile automatically: here only the account is checked.
	if !strings.HasPrefix(cuerpo, "usuario=admin cuenta=true perfil=") {
		t.Errorf("newly created session: %q", cuerpo)
	}

	admin, _, err := e.st.CuentaPorUsuario("admin")
	if err != nil {
		t.Fatal(err)
	}
	perfil, hay, err := e.st.PrimerPerfilDe(admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !hay {
		t.Skip("the admin account has no profiles in the store: cannot create a session with a profile")
	}
	token := "test-token"
	// The session is stored with the token hash, as auth does.
	if err := e.st.CrearSesion(hashTokenP29(token), admin.ID, perfil, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, cuerpo = e.get(t, rutaQuienP29, &http.Cookie{Name: "maku_sesion", Value: token})
	if want := fmt.Sprintf("usuario=admin cuenta=true perfil=%d perfilok=true", perfil); cuerpo != want {
		t.Errorf("session with a profile: %q, want %q", cuerpo, want)
	}
}

// After deactivating the account, the protected route redirects to /login.
func TestAceptacionCuentaDesactivada(t *testing.T) {
	e := montarP29(t)
	ck := e.sesion(t)
	if r, _ := e.get(t, rutaQuienP29, ck); r.StatusCode != http.StatusOK {
		t.Fatalf("before deactivating: %d", r.StatusCode)
	}
	c, _, _ := e.st.CuentaPorUsuario("admin")
	c.Activa = false
	if err := e.st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.get(t, rutaQuienP29, ck); !esRedirigeALogin(r) {
		t.Fatalf("deactivated account: %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
}

// Logging out of session A does not close session B of the same account.
func TestAceptacionLogoutSoloSesionActual(t *testing.T) {
	e := montarP29(t)
	a, b := e.sesion(t), e.sesion(t)
	req, _ := http.NewRequest("POST", e.srv.URL+"/logout", strings.NewReader(""))
	req.AddCookie(a)
	r, err := e.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r, _ := e.get(t, rutaQuienP29, a); !esRedirigeALogin(r) {
		t.Errorf("session A after logout: %d", r.StatusCode)
	}
	if r, _ := e.get(t, rutaQuienP29, b); r.StatusCode != http.StatusOK {
		t.Errorf("session B after A's logout: %d", r.StatusCode)
	}
}
