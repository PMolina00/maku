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

const rutaQuienP29 = "/aceptacion-p0029/quien"

// Ruta protegida (registrada vía registrarRutas, por tanto bajo exigirSesion) que
// vuelca lo que ven cuentaDe y perfilDe.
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
		t.Fatalf("login admin: %d con %d cookies", r.StatusCode, len(r.Cookies()))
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

// CA-1: login admin con la contraseña sembrada redirige, da cookie y la ruta protegida responde 200.
func TestAceptacionP29CA1LoginAdmin(t *testing.T) {
	e := montarP29(t)
	r, _ := e.login(t, "admin", "secreto")
	if r.StatusCode < 300 || r.StatusCode > 399 || r.Header.Get("Location") != "/" {
		t.Fatalf("obtenido %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
	if len(r.Cookies()) != 1 {
		t.Fatalf("se esperaba una cookie de sesión, hay %d", len(r.Cookies()))
	}
	if r2, _ := e.get(t, rutaQuienP29, r.Cookies()[0]); r2.StatusCode != http.StatusOK {
		t.Fatalf("ruta protegida con sesión: %d", r2.StatusCode)
	}
}

// CA-2: GET /login muestra los campos usuario y clave.
func TestAceptacionP29CA2FormularioLogin(t *testing.T) {
	e := montarP29(t)
	r, cuerpo := e.get(t, "/login", nil)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("obtenido %d", r.StatusCode)
	}
	for _, campo := range []string{"usuario", "clave"} {
		if !strings.Contains(cuerpo, `name="`+campo+`"`) {
			t.Errorf("falta el campo %q en el formulario", campo)
		}
	}
}

// CA-3: tres casos de 401 con mensaje idéntico y sin cookie.
func TestAceptacionP29CA3Login401Generico(t *testing.T) {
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
			t.Fatalf("%s: %d con %d cookies", cs.nombre, r.StatusCode, len(r.Cookies()))
		}
		if i == 0 {
			primero = cuerpo
		} else if cuerpo != primero {
			t.Errorf("%s: el mensaje difiere del primer caso", cs.nombre)
		}
	}
}

// CA-4: el sexto intento en un minuto desde la misma IP responde 429.
func TestAceptacionP29CA4Limite429(t *testing.T) {
	e := montarP29(t)
	for i := 0; i < 5; i++ {
		if r, _ := e.login(t, "admin", "mala"); r.StatusCode != http.StatusUnauthorized {
			t.Fatalf("intento %d: %d", i+1, r.StatusCode)
		}
	}
	if r, _ := e.login(t, "admin", "secreto"); r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("sexto intento: %d, se esperaba 429", r.StatusCode)
	}
}

// CA-6: cuentaDe y perfilDe dentro de un manejador protegido; cuentaDe sin sesión da ok=false.
func TestAceptacionP29CA6CuentaYPerfil(t *testing.T) {
	e := montarP29(t)
	if _, ok := cuentaDe(httptest.NewRequest("GET", "/", nil)); ok {
		t.Error("sin sesión cuentaDe debe dar ok=false")
	}
	ck := e.sesion(t)
	_, cuerpo := e.get(t, rutaQuienP29, ck)
	// Desde P-02b el login de una cuenta con un solo perfil lo fija solo: aquí solo se comprueba la cuenta.
	if !strings.HasPrefix(cuerpo, "usuario=admin cuenta=true perfil=") {
		t.Errorf("sesión recién creada: %q", cuerpo)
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
		t.Skip("la cuenta admin no tiene perfiles en el store: no se puede crear una sesión con perfil")
	}
	token := "token-aceptacion-p0029"
	// La sesión se guarda con el hash del token, igual que hace auth.
	if err := e.st.CrearSesion(hashTokenP29(token), admin.ID, perfil, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, cuerpo = e.get(t, rutaQuienP29, &http.Cookie{Name: "maku_sesion", Value: token})
	if want := fmt.Sprintf("usuario=admin cuenta=true perfil=%d perfilok=true", perfil); cuerpo != want {
		t.Errorf("sesión con perfil: %q, quería %q", cuerpo, want)
	}
}

// CA-7: al desactivar la cuenta, la ruta protegida redirige a /login.
func TestAceptacionP29CA7CuentaDesactivada(t *testing.T) {
	e := montarP29(t)
	ck := e.sesion(t)
	if r, _ := e.get(t, rutaQuienP29, ck); r.StatusCode != http.StatusOK {
		t.Fatalf("antes de desactivar: %d", r.StatusCode)
	}
	c, _, _ := e.st.CuentaPorUsuario("admin")
	c.Activa = false
	if err := e.st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	if r, _ := e.get(t, rutaQuienP29, ck); !esRedirigeALogin(r) {
		t.Fatalf("cuenta desactivada: %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
}

// CA-8: logout de la sesión A no cierra la sesión B de la misma cuenta.
func TestAceptacionP29CA8LogoutSoloSesionActual(t *testing.T) {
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
		t.Errorf("sesión A tras logout: %d", r.StatusCode)
	}
	if r, _ := e.get(t, rutaQuienP29, b); r.StatusCode != http.StatusOK {
		t.Errorf("sesión B tras logout de A: %d", r.StatusCode)
	}
}
