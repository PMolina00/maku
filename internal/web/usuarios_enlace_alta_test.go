package web

import (
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

const enlaceNuevoP76 = `<a class="dp-btn primary" href="/admin/usuarios/nuevo">New user</a>`

// sinRedirP76 makes a request without following redirects; ck may be nil.
func sinRedirP76(t *testing.T, metodo, srvURL, ruta string, ck *http.Cookie, datos url.Values) (int, string) {
	t.Helper()
	var cuerpo io.Reader
	if datos != nil {
		cuerpo = strings.NewReader(datos.Encode())
	}
	req, _ := http.NewRequest(metodo, srvURL+ruta, cuerpo)
	if datos != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srvURL)
	}
	if ck != nil {
		req.AddCookie(ck)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	return r.StatusCode, r.Header.Get("Location")
}

// "New user" link before the table and no sign-up form in the list.
func TestAceptacionEnlaceEnLista(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	i := strings.Index(cuerpo, enlaceNuevoP76)
	if i < 0 {
		t.Fatalf("missing link %s", enlaceNuevoP76)
	}
	if t0 := strings.Index(cuerpo, "<table"); t0 >= 0 && i > t0 {
		t.Error("the link must come before the table")
	}
	for _, f := range regexp.MustCompile(`(?is)<form[^>]*>`).FindAllString(cuerpo, -1) {
		if strings.Contains(strings.ToLower(f), `action="/admin/usuarios"`) {
			t.Errorf("the list still has the sign-up form: %s", f)
		}
	}
}

// Sign-up page with active navigation, form and fields.
func TestAceptacionPaginaAlta(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios/nuevo", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	hallado := false
	for _, f := range regexp.MustCompile(`(?is)<form[^>]*>`).FindAllString(cuerpo, -1) {
		l := strings.ToLower(f)
		if strings.Contains(l, `action="/admin/usuarios"`) && strings.Contains(l, `method="post"`) {
			hallado = true
		}
	}
	if !hallado {
		t.Error("no form method=post action=/admin/usuarios")
	}
	for _, n := range []string{"usuario", "clave", "rol", "administrar", "solicitar", "auto_aprobar"} {
		if !strings.Contains(cuerpo, `name="`+n+`"`) {
			t.Errorf("missing field %q", n)
		}
	}
	for _, v := range []string{`value="admin"`, `value="usuario"`, "Create account"} {
		if !strings.Contains(cuerpo, v) {
			t.Errorf("missing %s", v)
		}
	}
	activo := false
	for _, a := range regexp.MustCompile(`(?is)<a[^>]*>`).FindAllString(cuerpo, -1) {
		if strings.Contains(a, `href="/admin/usuarios"`) && strings.Contains(a, `aria-current="page"`) &&
			regexp.MustCompile(`class="[^"]*\bon\b[^"]*"`).MatchString(a) {
			activo = true
		}
	}
	if !activo {
		t.Error("the Users link is not active (aria-current=page and class on)")
	}
}

// Invalid data returns 400 with the sign-up page and the submitted values.
func TestAceptacionError400(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	_, base := pedir(t, srv.URL+"/admin/usuarios/nuevo", ck, "")
	casos := []struct{ nombre, usuario string }{
		{"existente", "sofi"},
		{"vacío", ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			antes := cuentasP43(t, st)
			est, _, cuerpo := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {c.usuario}, "clave": {"clave1234"}, "rol": {"admin"}})
			if est != http.StatusBadRequest {
				t.Fatalf("status %d, want 400", est)
			}
			if !strings.Contains(cuerpo, `action="/admin/usuarios"`) || !strings.Contains(cuerpo, "Create account") {
				t.Error("not the sign-up page")
			}
			if strings.Contains(cuerpo, "<table") {
				t.Error("rendered the list instead of the sign-up page")
			}
			if cuerpo == base {
				t.Error("shows no error message")
			}
			if c.usuario != "" && !strings.Contains(cuerpo, `value="`+c.usuario+`"`) {
				t.Errorf("does not keep the user %q", c.usuario)
			}
			rolOK := false
			for _, o := range regexp.MustCompile(`(?is)<option[^>]*>`).FindAllString(cuerpo, -1) {
				if strings.Contains(o, `value="admin"`) && strings.Contains(o, "selected") {
					rolOK = true
				}
			}
			if !rolOK {
				t.Error("does not keep the admin role selected")
			}
			if cuentasP43(t, st) != antes {
				t.Error("the number of accounts changed")
			}
		})
	}
}

// No open registration.
func TestAceptacionSinRegistroLibre(t *testing.T) {
	srv, _, st := entornoAdmin(t, new(int))
	antes := cuentasP43(t, st)
	alta := url.Values{"usuario": {"intruso"}, "clave": {"clave1234"}, "rol": {"admin"}}
	casos := []struct {
		nombre, metodo, ruta string
		datos                url.Values
	}{
		{"GET nuevo", "GET", "/admin/usuarios/nuevo", nil},
		{"GET registro", "GET", "/registro", nil},
		{"POST alta", "POST", "/admin/usuarios", alta},
	}
	for _, c := range casos {
		t.Run("without session "+c.nombre, func(t *testing.T) {
			est, loc := sinRedirP76(t, c.metodo, srv.URL, c.ruta, nil, c.datos)
			if est < 300 || est > 399 || !strings.HasPrefix(loc, "/login") {
				t.Errorf("status %d Location %q, want redirect to /login", est, loc)
			}
		})
	}
	if _, hay, _ := st.CuentaPorUsuario("intruso"); hay || cuentasP43(t, st) != antes {
		t.Error("an account was created without a session")
	}

	_, login := pedir(t, srv.URL+"/login", nil, "")
	if strings.Contains(login, `href="/admin/usuarios`) {
		t.Error("/login links to /admin/usuarios")
	}
	if strings.Contains(strings.ToLower(login), "registr") {
		t.Error("/login offers sign-up")
	}

	h, _ := bcrypt.GenerateFromPassword([]byte("luis1234"), bcrypt.MinCost)
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Administrar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"luis"}, "clave": {"luis1234"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	var ck *http.Cookie
	for _, c := range r.Cookies() {
		if c.Name == cookieSesion {
			ck = c
		}
	}
	if ck == nil {
		t.Fatal("luis got no session")
	}
	antes = cuentasP43(t, st)
	for _, c := range []struct {
		nombre, metodo, ruta string
		datos                url.Values
	}{
		{"GET nuevo", "GET", "/admin/usuarios/nuevo", nil},
		{"POST alta", "POST", "/admin/usuarios", alta},
	} {
		t.Run("user role "+c.nombre, func(t *testing.T) {
			est, _ := sinRedirP76(t, c.metodo, srv.URL, c.ruta, ck, c.datos)
			if est != http.StatusForbidden {
				t.Errorf("status %d, want 403", est)
			}
		})
	}
	if _, hay, _ := st.CuentaPorUsuario("intruso"); hay || cuentasP43(t, st) != antes {
		t.Error("an account with the user role was created")
	}
}
