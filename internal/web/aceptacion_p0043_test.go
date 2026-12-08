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

// altaP43 hace POST /admin/usuarios sin seguir redirecciones. origen vacío = el del servidor.
func altaP43(t *testing.T, srvURL string, ck *http.Cookie, origen string, datos url.Values) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", srvURL+"/admin/usuarios", strings.NewReader(datos.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origen == "" {
		origen = srvURL
	}
	req.Header.Set("Origin", origen)
	req.AddCookie(ck)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header.Get("Location"), string(b)
}

func loginP43(t *testing.T, srvURL, usuario, clave string) int {
	t.Helper()
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srvURL+"/login", url.Values{"usuario": {usuario}, "clave": {clave}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

func cuentasP43(t *testing.T, st *store.Store) int {
	t.Helper()
	l, err := st.ListarCuentas()
	if err != nil {
		t.Fatal(err)
	}
	return len(l)
}

// CA-1: el formulario de alta está en la página.
// Pide /admin/usuarios/nuevo: el formulario se mudó allí desde la lista.
func TestAceptacionP43CA1Formulario(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios/nuevo", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	form := regexp.MustCompile(`(?is)<form[^>]*>`)
	hallado := false
	for _, f := range form.FindAllString(cuerpo, -1) {
		l := strings.ToLower(f)
		if strings.Contains(l, `action="/admin/usuarios"`) && strings.Contains(l, `method="post"`) {
			hallado = true
		}
	}
	if !hallado {
		t.Fatal("no hay un form method=post action=/admin/usuarios")
	}
	for _, n := range []string{"usuario", "clave", "rol", "administrar", "solicitar", "auto_aprobar"} {
		if !regexp.MustCompile(`name="` + n + `"`).MatchString(cuerpo) {
			t.Errorf("falta el campo %q", n)
		}
	}
	for _, v := range []string{`value="admin"`, `value="usuario"`} {
		if !strings.Contains(cuerpo, v) {
			t.Errorf("falta la opción %s", v)
		}
	}
}

// CA-2: alta correcta, hash bcrypt y login de la cuenta nueva.
func TestAceptacionP43CA2Alta(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	est, loc, _ := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {"sofi"}, "clave": {"sofi1234"}, "rol": {"usuario"}, "solicitar": {"on"}})
	if est != http.StatusSeeOther || loc != "/admin/usuarios" {
		t.Fatalf("estado %d Location %q, quería 303 /admin/usuarios", est, loc)
	}
	c, hay, err := st.CuentaPorUsuario("sofi")
	if err != nil || !hay {
		t.Fatalf("no se creó sofi: %v", err)
	}
	if c.Rol != "usuario" || !c.Solicitar || c.Administrar || c.AutoAprobar {
		t.Errorf("rol/casillas incorrectos: %+v", c)
	}
	if !strings.HasPrefix(c.Hash, "$2") || c.Hash == "sofi1234" || bcrypt.CompareHashAndPassword([]byte(c.Hash), []byte("sofi1234")) != nil {
		t.Errorf("hash no es bcrypt de la clave: %q", c.Hash)
	}
	if e := loginP43(t, srv.URL, "sofi", "sofi1234"); e != http.StatusSeeOther {
		t.Errorf("login correcto: estado %d, quería 303", e)
	}
	if e := loginP43(t, srv.URL, "sofi", "otra-clave"); e == http.StatusSeeOther || e == 200 {
		t.Errorf("login con clave errónea no debería abrir sesión: estado %d", e)
	}
}

// CA-3: 403 sin crear la cuenta, con rol usuario y con Origin de otro host.
func TestAceptacionP43CA3Prohibido(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	datos := url.Values{"usuario": {"nueva"}, "clave": {"nueva1234"}, "rol": {"usuario"}}

	est, _, _ := altaP43(t, srv.URL, ck, "http://otro.example", datos)
	if est != http.StatusForbidden {
		t.Errorf("origen ajeno: estado %d, quería 403", est)
	}
	if _, hay, _ := st.CuentaPorUsuario("nueva"); hay {
		t.Error("origen ajeno: se creó la cuenta")
	}
}

// CA-3 (rol usuario): una cuenta de rol usuario, aunque tenga administrar=1, recibe 403.
func TestAceptacionP43CA3RolUsuario(t *testing.T) {
	srv, _, st := entornoAdmin(t, new(int))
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
	est, _, cuerpo := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {"nueva"}, "clave": {"nueva1234"}, "rol": {"usuario"}})
	if est != http.StatusForbidden || !strings.Contains(cuerpo, "mk-error") {
		t.Errorf("estado %d, quería 403 con la página de error", est)
	}
	if _, hay, _ := st.CuentaPorUsuario("nueva"); hay {
		t.Error("se creó la cuenta")
	}
}

// CA-4: validaciones con 400 y mensaje; límites aceptados con 303.
func TestAceptacionP43CA4Validacion(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	_, base := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	rechazados := []struct{ nombre, usuario, clave, rol string }{
		{"corto", "ab", "clave1234", "usuario"},
		{"33 caracteres", strings.Repeat("a", 33), "clave1234", "usuario"},
		{"espacio", "so fi", "clave1234", "usuario"},
		{"signo", "sofi!", "clave1234", "usuario"},
		{"clave de 7", "nuevo", "1234567", "usuario"},
		{"rol root", "nuevo", "clave1234", "root"},
		{"repetido admin", "admin", "clave1234", "usuario"},
		{"repetido SOFI", "SOFI", "clave1234", "usuario"},
	}
	for _, c := range rechazados {
		t.Run(c.nombre, func(t *testing.T) {
			antes := cuentasP43(t, st)
			est, _, cuerpo := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {c.usuario}, "clave": {c.clave}, "rol": {c.rol}})
			if est != http.StatusBadRequest {
				t.Errorf("estado %d, quería 400", est)
			}
			if cuerpo == base || !strings.Contains(cuerpo, "<form") {
				t.Errorf("la página no muestra un mensaje de error junto al formulario")
			}
			if cuentasP43(t, st) != antes {
				t.Errorf("cambió el número de cuentas")
			}
		})
	}
	aceptados := []struct{ nombre, usuario, clave string }{
		{"3 caracteres", "abc", "clave1234"},
		{"32 caracteres", strings.Repeat("b", 32), "clave1234"},
		{"con signos válidos", "a.b-c_1", "12345678"},
	}
	for _, c := range aceptados {
		t.Run(c.nombre, func(t *testing.T) {
			est, _, _ := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {c.usuario}, "clave": {c.clave}, "rol": {"usuario"}})
			if est != http.StatusSeeOther {
				t.Errorf("estado %d, quería 303", est)
			}
			if _, hay, _ := st.CuentaPorUsuario(c.usuario); !hay {
				t.Errorf("no se creó %q", c.usuario)
			}
		})
	}
}

// CA-5: rol admin activa las tres casillas aunque no se envíen.
func TestAceptacionP43CA5RolAdmin(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	est, _, _ := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {"jefa"}, "clave": {"jefa1234"}, "rol": {"admin"}})
	if est != http.StatusSeeOther {
		t.Fatalf("estado %d, quería 303", est)
	}
	c, hay, err := st.CuentaPorUsuario("jefa")
	if err != nil || !hay {
		t.Fatalf("no se creó jefa: %v", err)
	}
	if c.Rol != "admin" || !c.Administrar || !c.Solicitar || !c.AutoAprobar {
		t.Errorf("casillas incorrectas: %+v", c)
	}
}
