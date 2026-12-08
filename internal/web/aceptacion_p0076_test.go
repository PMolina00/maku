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

const enlaceNuevoP76 = `<a class="dp-btn primary" href="/admin/usuarios/nuevo">Nuevo usuario</a>`

// sinRedirP76 hace una petición sin seguir redirecciones; ck puede ser nil.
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

// CA-1: enlace "Nuevo usuario" antes de la tabla y sin formulario de alta en la lista.
func TestAceptacionP76CA1EnlaceEnLista(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	i := strings.Index(cuerpo, enlaceNuevoP76)
	if i < 0 {
		t.Fatalf("falta el enlace %s", enlaceNuevoP76)
	}
	if t0 := strings.Index(cuerpo, "<table"); t0 >= 0 && i > t0 {
		t.Error("el enlace debe ir antes de la tabla")
	}
	for _, f := range regexp.MustCompile(`(?is)<form[^>]*>`).FindAllString(cuerpo, -1) {
		if strings.Contains(strings.ToLower(f), `action="/admin/usuarios"`) {
			t.Errorf("la lista aún tiene el formulario de alta: %s", f)
		}
	}
}

// CA-2: página de alta con navegación activa, formulario y campos.
func TestAceptacionP76CA2PaginaAlta(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios/nuevo", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	hallado := false
	for _, f := range regexp.MustCompile(`(?is)<form[^>]*>`).FindAllString(cuerpo, -1) {
		l := strings.ToLower(f)
		if strings.Contains(l, `action="/admin/usuarios"`) && strings.Contains(l, `method="post"`) {
			hallado = true
		}
	}
	if !hallado {
		t.Error("no hay un form method=post action=/admin/usuarios")
	}
	for _, n := range []string{"usuario", "clave", "rol", "administrar", "solicitar", "auto_aprobar"} {
		if !strings.Contains(cuerpo, `name="`+n+`"`) {
			t.Errorf("falta el campo %q", n)
		}
	}
	for _, v := range []string{`value="admin"`, `value="usuario"`, "Crear cuenta"} {
		if !strings.Contains(cuerpo, v) {
			t.Errorf("falta %s", v)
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
		t.Error("el enlace Usuarios no está activo (aria-current=page y clase on)")
	}
}

// CA-3: datos inválidos devuelven 400 con la página de alta y los valores enviados.
func TestAceptacionP76CA3Error400(t *testing.T) {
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
				t.Fatalf("estado %d, quería 400", est)
			}
			if !strings.Contains(cuerpo, `action="/admin/usuarios"`) || !strings.Contains(cuerpo, "Crear cuenta") {
				t.Error("no es la página de alta")
			}
			if strings.Contains(cuerpo, "<table") {
				t.Error("pintó la lista en vez de la página de alta")
			}
			if cuerpo == base {
				t.Error("no muestra mensaje de error")
			}
			if c.usuario != "" && !strings.Contains(cuerpo, `value="`+c.usuario+`"`) {
				t.Errorf("no conserva el usuario %q", c.usuario)
			}
			rolOK := false
			for _, o := range regexp.MustCompile(`(?is)<option[^>]*>`).FindAllString(cuerpo, -1) {
				if strings.Contains(o, `value="admin"`) && strings.Contains(o, "selected") {
					rolOK = true
				}
			}
			if !rolOK {
				t.Error("no conserva el rol admin seleccionado")
			}
			if cuentasP43(t, st) != antes {
				t.Error("cambió el número de cuentas")
			}
		})
	}
}

// CA-4: sin registro libre.
func TestAceptacionP76CA4SinRegistroLibre(t *testing.T) {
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
		t.Run("sin sesión "+c.nombre, func(t *testing.T) {
			est, loc := sinRedirP76(t, c.metodo, srv.URL, c.ruta, nil, c.datos)
			if est < 300 || est > 399 || !strings.HasPrefix(loc, "/login") {
				t.Errorf("estado %d Location %q, quería redirección a /login", est, loc)
			}
		})
	}
	if _, hay, _ := st.CuentaPorUsuario("intruso"); hay || cuentasP43(t, st) != antes {
		t.Error("se creó una cuenta sin sesión")
	}

	_, login := pedir(t, srv.URL+"/login", nil, "")
	if strings.Contains(login, `href="/admin/usuarios`) {
		t.Error("/login enlaza a /admin/usuarios")
	}
	if strings.Contains(strings.ToLower(login), "registr") {
		t.Error("/login ofrece registrarse")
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
		t.Fatal("luis no obtuvo sesión")
	}
	antes = cuentasP43(t, st)
	for _, c := range []struct {
		nombre, metodo, ruta string
		datos                url.Values
	}{
		{"GET nuevo", "GET", "/admin/usuarios/nuevo", nil},
		{"POST alta", "POST", "/admin/usuarios", alta},
	} {
		t.Run("rol usuario "+c.nombre, func(t *testing.T) {
			est, _ := sinRedirP76(t, c.metodo, srv.URL, c.ruta, ck, c.datos)
			if est != http.StatusForbidden {
				t.Errorf("estado %d, quería 403", est)
			}
		})
	}
	if _, hay, _ := st.CuentaPorUsuario("intruso"); hay || cuentasP43(t, st) != antes {
		t.Error("se creó una cuenta con rol usuario")
	}
}
