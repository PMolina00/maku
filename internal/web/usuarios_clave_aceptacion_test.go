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

// acPreparar crea dos cuentas "usuario" con sesiones abiertas (dos para sofi, una para otra).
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
			t.Fatalf("login de %s: %v", usuario, err)
		}
		r.Body.Close()
		return r.Cookies()[0]
	}
	e.sesionesSofi = []*http.Cookie{login("sofi"), login("sofi")}
	e.sesionOtra = login("otra")
	return e
}

// acAbierta dice si la sesión sigue viva: una sesión cerrada acaba en /login.
func acAbierta(t *testing.T, e *acEntorno, ck *http.Cookie) bool {
	t.Helper()
	r, _ := pedir(t, e.srv.URL+"/admin", ck, "")
	return r.Request.URL.Path != "/login"
}

func acHash(t *testing.T, e *acEntorno, id int64) string {
	t.Helper()
	c, ok, err := e.st.CuentaPorID(id)
	if err != nil || !ok {
		t.Fatalf("cuenta %d: ok=%v err=%v", id, ok, err)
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

// CA-1 (a): clave válida cambia el hash, cierra las sesiones de la cuenta (solo de ella) y redirige a la edición.
func TestAceptacionClaveValida(t *testing.T) {
	e := acPreparar(t)
	nueva := "nueva-clave-segura"
	r, _ := acPost(t, e, e.idSofi, nueva, e.admin, e.srv.URL)
	if r.StatusCode < 300 || r.StatusCode > 399 {
		t.Fatalf("estado %d, quería redirección", r.StatusCode)
	}
	if loc := r.Header.Get("Location"); loc != fmt.Sprintf("/admin/usuarios/%d", e.idSofi) {
		t.Errorf("Location = %q", loc)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(acHash(t, e, e.idSofi)), []byte(nueva)); err != nil {
		t.Errorf("el hash nuevo no valida la clave: %v", err)
	}
	for i, ck := range e.sesionesSofi {
		if acAbierta(t, e, ck) {
			t.Errorf("la sesión %d de sofi sigue abierta", i)
		}
	}
	if !acAbierta(t, e, e.sesionOtra) {
		t.Error("la sesión de otra cuenta se cerró")
	}
	// Límite exacto: 72 bytes y 8 caracteres son válidos.
	for _, c := range []string{strings.Repeat("a", 72), "12345678"} {
		if r, _ := acPost(t, e, e.idOtra, c, e.admin, e.srv.URL); r.StatusCode < 300 || r.StatusCode > 399 {
			t.Errorf("clave de %d bytes: estado %d", len(c), r.StatusCode)
		}
	}
}

// CA-1 (b) y (c): rechazos sin cambiar el hash ni cerrar sesiones.
func TestAceptacionClaveRechazos(t *testing.T) {
	e := acPreparar(t)
	hashAntes := acHash(t, e, e.idSofi)
	// Sesión de usuario sin permiso "cuentas".
	sinPermiso := e.sesionOtra
	casos := []struct {
		nombre, clave, origen string
		ck                    *http.Cookie
		estado                int
		mensaje               []string
	}{
		{"7 caracteres", "1234567", e.srv.URL, e.admin, 400, []string{"mínimo", "8"}},
		{"73 bytes", strings.Repeat("a", 73), e.srv.URL, e.admin, 400, []string{"máximo", "72"}},
		{"sin permiso", "clave-valida-123", e.srv.URL, sinPermiso, 403, nil},
		{"otro origen", "clave-valida-123", "http://otro.example", e.admin, 403, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r, cuerpo := acPost(t, e, e.idSofi, c.clave, c.ck, c.origen)
			if r.StatusCode != c.estado {
				t.Fatalf("estado %d, quería %d", r.StatusCode, c.estado)
			}
			for _, s := range c.mensaje {
				if !strings.Contains(strings.ToLower(cuerpo), s) {
					t.Errorf("falta %q en la página", s)
				}
			}
			if h := acHash(t, e, e.idSofi); h != hashAntes {
				t.Error("el hash cambió")
			}
			for i, ck := range e.sesionesSofi {
				if !acAbierta(t, e, ck) {
					t.Errorf("la sesión %d de sofi se cerró", i)
				}
			}
		})
	}
}

// CA-2: la página de edición trae el formulario de contraseña nueva.
func TestAceptacionClaveFormulario(t *testing.T) {
	e := acPreparar(t)
	r, cuerpo := pedir(t, fmt.Sprintf("%s/admin/usuarios/%d", e.srv.URL, e.idSofi), e.admin, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d", r.StatusCode)
	}
	accion := fmt.Sprintf(`action="/admin/usuarios/%d/clave"`, e.idSofi)
	i := strings.Index(cuerpo, accion)
	if i < 0 {
		t.Fatalf("falta %s", accion)
	}
	ini := strings.LastIndex(cuerpo[:i], "<form")
	fin := strings.Index(cuerpo[i:], "</form>")
	if ini < 0 || fin < 0 {
		t.Fatal("no se encuentra el <form> completo")
	}
	f := strings.ToLower(cuerpo[ini : i+fin])
	if !strings.Contains(f, `method="post"`) {
		t.Error("el formulario no es method POST")
	}
	if !strings.Contains(f, `type="password"`) || !strings.Contains(f, `name="clave"`) {
		t.Error("falta el campo de contraseña `clave`")
	}
}
