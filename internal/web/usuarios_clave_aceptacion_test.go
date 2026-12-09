package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

const acClaveVieja = "clave-vieja-123"

type acEntorno struct {
	srv            *srvAlias
	admin          *http.Cookie
	st             *store.Store
	idSofi, idOtra int64
	sesionesSofi   []*http.Cookie
	sesionOtra     *http.Cookie
}

type srvAlias = struct {
	URL string
}

// acPreparar creates two "usuario" accounts with open sessions (two for sofi, one for another).
func acPreparar(t *testing.T) *acEntorno {
	t.Helper()
	srv, ckAdmin, st := entornoAdmin(t, new(int))
	h, _ := bcrypt.GenerateFromPassword([]byte(acClaveVieja), bcrypt.MinCost)
	e := &acEntorno{srv: &srvAlias{URL: srv.URL}, admin: ckAdmin, st: st}
	var err error
	if e.idSofi, err = st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	if e.idOtra, err = st.CrearCuenta(store.Cuenta{Usuario: "otra", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	login := func(usuario string) *http.Cookie {
		cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {usuario}, "clave": {acClaveVieja}})
		if err != nil || len(r.Cookies()) != 1 {
			t.Fatalf("login of %s: %v", usuario, err)
		}
		r.Body.Close()
		return r.Cookies()[0]
	}
	e.sesionesSofi = []*http.Cookie{login("sofi"), login("sofi")}
	e.sesionOtra = login("otra")
	return e
}

// acAbierta reports whether the session is still alive: a closed session ends up at /login.
func acAbierta(t *testing.T, e *acEntorno, ck *http.Cookie) bool {
	t.Helper()
	r, _ := pedir(t, e.srv.URL+"/admin", ck, "")
	return r.Request.URL.Path != "/login"
}

func acHash(t *testing.T, e *acEntorno, id int64) string {
	t.Helper()
	c, ok, err := e.st.CuentaPorID(id)
	if err != nil || !ok {
		t.Fatalf("account %d: ok=%v err=%v", id, ok, err)
	}
	return c.Hash
}

func acPost(t *testing.T, e *acEntorno, id int64, clave string, ck *http.Cookie, origen string) (*http.Response, string) {
	t.Helper()
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/admin/usuarios/%d/clave", e.srv.URL, id), strings.NewReader(url.Values{"clave": {clave}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origen != "" {
		req.Header.Set("Origin", origen)
	}
	req.AddCookie(ck)
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	var sb strings.Builder
	buf := make([]byte, 4096)
	for {
		n, err := r.Body.Read(buf)
		sb.Write(buf[:n])
		if err != nil {
			break
		}
	}
	return r, sb.String()
}

// A valid password changes the hash, closes the account's sessions (only its own) and redirects to the edit page.
func TestAceptacionClaveValida(t *testing.T) {
	e := acPreparar(t)
	nueva := "nueva-clave-segura"
	r, _ := acPost(t, e, e.idSofi, nueva, e.admin, e.srv.URL)
	if r.StatusCode < 300 || r.StatusCode > 399 {
		t.Fatalf("status %d, want redirect", r.StatusCode)
	}
	if loc := r.Header.Get("Location"); loc != fmt.Sprintf("/admin/usuarios/%d", e.idSofi) {
		t.Errorf("Location = %q", loc)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(acHash(t, e, e.idSofi)), []byte(nueva)); err != nil {
		t.Errorf("the new hash does not validate the password: %v", err)
	}
	for i, ck := range e.sesionesSofi {
		if acAbierta(t, e, ck) {
			t.Errorf("sofi's session %d is still open", i)
		}
	}
	if !acAbierta(t, e, e.sesionOtra) {
		t.Error("the other account's session was closed")
	}
	// Exact limit: 72 bytes and 8 characters are valid.
	for _, c := range []string{strings.Repeat("a", 72), "12345678"} {
		if r, _ := acPost(t, e, e.idOtra, c, e.admin, e.srv.URL); r.StatusCode < 300 || r.StatusCode > 399 {
			t.Errorf("password of %d bytes: status %d", len(c), r.StatusCode)
		}
	}
}

// Rejections without changing the hash or closing sessions.
func TestAceptacionClaveRechazos(t *testing.T) {
	e := acPreparar(t)
	hashAntes := acHash(t, e, e.idSofi)
	// User session without the "cuentas" permission.
	sinPermiso := e.sesionOtra
	casos := []struct {
		nombre, clave, origen string
		ck                    *http.Cookie
		estado                int
		mensaje               []string
	}{
		{"7 caracteres", "1234567", e.srv.URL, e.admin, 400, []string{"at least", "8"}},
		{"73 bytes", strings.Repeat("a", 73), e.srv.URL, e.admin, 400, []string{"at most", "72"}},
		{"sin permiso", "clave-valida-123", e.srv.URL, sinPermiso, 403, nil},
		{"otro origen", "clave-valida-123", "http://otro.example", e.admin, 403, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r, cuerpo := acPost(t, e, e.idSofi, c.clave, c.ck, c.origen)
			if r.StatusCode != c.estado {
				t.Fatalf("status %d, want %d", r.StatusCode, c.estado)
			}
			for _, s := range c.mensaje {
				if !strings.Contains(strings.ToLower(cuerpo), s) {
					t.Errorf("missing %q on the page", s)
				}
			}
			if h := acHash(t, e, e.idSofi); h != hashAntes {
				t.Error("the hash changed")
			}
			for i, ck := range e.sesionesSofi {
				if !acAbierta(t, e, ck) {
					t.Errorf("sofi's session %d was closed", i)
				}
			}
		})
	}
}

// The edit page carries the new password form.
func TestAceptacionClaveFormulario(t *testing.T) {
	e := acPreparar(t)
	r, cuerpo := pedir(t, fmt.Sprintf("%s/admin/usuarios/%d", e.srv.URL, e.idSofi), e.admin, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d", r.StatusCode)
	}
	accion := fmt.Sprintf(`action="/admin/usuarios/%d/clave"`, e.idSofi)
	i := strings.Index(cuerpo, accion)
	if i < 0 {
		t.Fatalf("missing %s", accion)
	}
	ini := strings.LastIndex(cuerpo[:i], "<form")
	fin := strings.Index(cuerpo[i:], "</form>")
	if ini < 0 || fin < 0 {
		t.Fatal("the complete <form> was not found")
	}
	f := strings.ToLower(cuerpo[ini : i+fin])
	if !strings.Contains(f, `method="post"`) {
		t.Error("the form is not method POST")
	}
	if !strings.Contains(f, `type="password"`) || !strings.Contains(f, `name="clave"`) {
		t.Error("missing the `clave` password field")
	}
}
