package web

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

var (
	etiquetaInputP46  = regexp.MustCompile(`<input[^>]*>`)
	etiquetaOptionP46 = regexp.MustCompile(`<option[^>]*>`)
)

// marcadaP46 reports whether the <input> with that name carries "checked".
func marcadaP46(cuerpo, name string) (existe, marcada bool) {
	for _, tag := range etiquetaInputP46.FindAllString(cuerpo, -1) {
		if strings.Contains(tag, `name="`+name+`"`) {
			return true, strings.Contains(tag, "checked")
		}
	}
	return false, false
}

// seleccionadaP46 reports whether the <option> with that value carries "selected".
func seleccionadaP46(cuerpo, valor string) bool {
	for _, tag := range etiquetaOptionP46.FindAllString(cuerpo, -1) {
		if strings.Contains(tag, `value="`+valor+`"`) {
			return strings.Contains(tag, "selected")
		}
	}
	return false
}

func postP46(t *testing.T, e *entornoP29, ck *http.Cookie, id int64, origen string, datos url.Values) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/admin/usuarios/%d", e.srv.URL, id), strings.NewReader(datos.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origen == "" {
		origen = e.srv.URL
	}
	req.Header.Set("Origin", origen)
	req.AddCookie(ck)
	r, err := e.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header, string(b)
}

func cuentaDeP46(t *testing.T, e *entornoP29, usuario string) store.Cuenta {
	t.Helper()
	c, ok, err := e.st.CuentaPorUsuario(usuario)
	if err != nil || !ok {
		t.Fatalf("account %s: ok=%t err=%v", usuario, ok, err)
	}
	return c
}

func formP46(rol, admin, solicitar, auto, activa string) url.Values {
	return url.Values{"rol": {rol}, "administrar": {admin}, "solicitar": {solicitar}, "auto_aprobar": {auto}, "activa": {activa}}
}

// GET with stored values, 404 for an unknown id, 403 for the user role (GET and POST).
func TestAceptacionFormularioYPermiso(t *testing.T) {
	e := montarP29(t)
	ckAdmin := e.sesion(t)
	// sofi: solicitar=1, administrar=1 (cuentaP36 uses solicitar, administrar), auto_aprobar=0
	idSofi, ckSofi := cuentaP36(t, e, "sofi", false, true)
	c := cuentaDeP46(t, e, "sofi")
	c.AutoAprobar = true
	if err := e.st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}

	r, cuerpo := e.get(t, fmt.Sprintf("/admin/usuarios/%d", idSofi), ckAdmin)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET admin: %d", r.StatusCode)
	}
	if !strings.Contains(cuerpo, "sofi") || !strings.Contains(cuerpo, "<form") {
		t.Errorf("the form does not show the user")
	}
	for name, quiere := range map[string]bool{"administrar": true, "solicitar": false, "auto_aprobar": true, "activa": true} {
		existe, marcada := marcadaP46(cuerpo, name)
		if !existe || marcada != quiere {
			t.Errorf("checkbox %s: exists=%t checked=%t, want checked=%t", name, existe, marcada, quiere)
		}
	}
	if !seleccionadaP46(cuerpo, "usuario") {
		t.Errorf("the current role (user) is not selected")
	}

	if r, _ := e.get(t, "/admin/usuarios/999999", ckAdmin); r.StatusCode != http.StatusNotFound {
		t.Errorf("unknown id: %d, want 404", r.StatusCode)
	}

	if r, _ := e.get(t, fmt.Sprintf("/admin/usuarios/%d", idSofi), ckSofi); r.StatusCode != http.StatusForbidden {
		t.Errorf("GET as sofi: %d, want 403", r.StatusCode)
	}
	if st, _, _ := postP46(t, e, ckSofi, idSofi, "", formP46("admin", "1", "1", "1", "1")); st != http.StatusForbidden {
		t.Errorf("POST as sofi: %d, want 403", st)
	}
	if cuentaDeP46(t, e, "sofi").Rol != "usuario" {
		t.Error("sofi's role should not have changed")
	}
}

// Save, redirect, later GET, admin role forces checkboxes, foreign Origin 403.
func TestAceptacionGuardar(t *testing.T) {
	e := montarP29(t)
	ckAdmin := e.sesion(t)
	id, _ := cuentaP36(t, e, "sofi", false, false)

	st, h, _ := postP46(t, e, ckAdmin, id, "", formP46("usuario", "1", "0", "1", "1"))
	if st != http.StatusSeeOther || h.Get("Location") != "/admin/usuarios" {
		t.Fatalf("POST: %d Location=%q", st, h.Get("Location"))
	}
	c := cuentaDeP46(t, e, "sofi")
	if c.Rol != "usuario" || !c.Administrar || c.Solicitar || !c.AutoAprobar || !c.Activa {
		t.Errorf("stored account = %+v", c)
	}
	_, cuerpo := e.get(t, fmt.Sprintf("/admin/usuarios/%d", id), ckAdmin)
	for name, quiere := range map[string]bool{"administrar": true, "solicitar": false, "auto_aprobar": true} {
		if _, marcada := marcadaP46(cuerpo, name); marcada != quiere {
			t.Errorf("later GET, checkbox %s checked=%t, want %t", name, marcada, quiere)
		}
	}

	// role=admin forces the three checkboxes even if they arrive unchecked.
	if st, _, _ := postP46(t, e, ckAdmin, id, "", formP46("admin", "0", "0", "0", "1")); st != http.StatusSeeOther {
		t.Fatalf("POST admin role: %d", st)
	}
	c = cuentaDeP46(t, e, "sofi")
	if c.Rol != "admin" || !c.Administrar || !c.Solicitar || !c.AutoAprobar {
		t.Errorf("admin role without the three checkboxes: %+v", c)
	}

	// Foreign Origin: 403 and no changes.
	st, _, _ = postP46(t, e, ckAdmin, id, "http://evil.example", formP46("usuario", "0", "0", "0", "0"))
	if st != http.StatusForbidden {
		t.Errorf("foreign Origin: %d, want 403", st)
	}
	c2 := cuentaDeP46(t, e, "sofi")
	if c2.Rol != "admin" || !c2.Activa {
		t.Errorf("a foreign Origin changed the account: %+v", c2)
	}
}

// Deactivating closes all sessions and blocks login.
func TestAceptacionDesactivar(t *testing.T) {
	e := montarP29(t)
	ckAdmin := e.sesion(t)
	id, ck1 := cuentaP36(t, e, "sofi", false, false)
	r, _ := e.login(t, "sofi", "clave36")
	if len(r.Cookies()) != 1 {
		t.Fatalf("second login: %d cookies", len(r.Cookies()))
	}
	ck2 := r.Cookies()[0]
	for _, ck := range []*http.Cookie{ck1, ck2} {
		if r, _ := e.get(t, "/", ck); esRedirigeALogin(r) {
			t.Fatal("sofi's session should be valid before deactivating")
		}
	}

	if st, _, _ := postP46(t, e, ckAdmin, id, "", formP46("usuario", "0", "1", "0", "0")); st != http.StatusSeeOther {
		t.Fatalf("deactivate: %d", st)
	}
	for _, ck := range []*http.Cookie{ck1, ck2} {
		if _, _, ok := e.a.Sesion(ck.Value); ok {
			t.Error("the previous session still exists in the database")
		}
		if r, _ := e.get(t, "/", ck); !esRedirigeALogin(r) {
			t.Errorf("previous cookie does not redirect to login: %d %q", r.StatusCode, r.Header.Get("Location"))
		}
	}
	if r, _ := e.login(t, "sofi", "clave36"); len(r.Cookies()) != 0 {
		t.Errorf("login of a deactivated account opened a session (%d)", r.StatusCode)
	}
}

// The system is never left without an active admin; with another active admin it is accepted.
func TestAceptacionUltimoAdmin(t *testing.T) {
	casos := []struct {
		nombre string
		datos  url.Values
	}{
		{"quitar rol", formP46("usuario", "1", "1", "1", "1")},
		{"desactivar", formP46("admin", "1", "1", "1", "0")},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := montarP29(t)
			ck := e.sesion(t)
			admin := cuentaDeP46(t, e, "admin")
			st, _, cuerpo := postP46(t, e, ck, admin.ID, "", c.datos)
			if st != http.StatusBadRequest {
				t.Fatalf("status %d, want 400", st)
			}
			if !strings.Contains(strings.ToLower(cuerpo), "admin") {
				t.Errorf("no message explaining the rule: %q", cuerpo)
			}
			if after := cuentaDeP46(t, e, "admin"); after != admin {
				t.Errorf("the account changed: before %+v after %+v", admin, after)
			}

			// With a second active admin account it is accepted.
			h, _ := bcrypt.GenerateFromPassword([]byte("otra"), bcrypt.MinCost)
			if _, err := e.st.CrearCuenta(store.Cuenta{Usuario: "otro", Hash: string(h), Rol: "admin",
				Administrar: true, Solicitar: true, AutoAprobar: true, Activa: true, Creada: time.Now().Unix()}); err != nil {
				t.Fatal(err)
			}
			if st, _, _ := postP46(t, e, ck, admin.ID, "", c.datos); st != http.StatusSeeOther {
				t.Errorf("with a second admin: %d, want 303", st)
			}
		})
	}
}

// The list links each account to its form.
func TestAceptacionEnlacesEnLista(t *testing.T) {
	e := montarP29(t)
	ck := e.sesion(t)
	idSofi, _ := cuentaP36(t, e, "sofi", false, false)
	idAdmin := cuentaDeP46(t, e, "admin").ID
	r, cuerpo := e.get(t, "/admin/usuarios", ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /admin/usuarios: %d", r.StatusCode)
	}
	for _, id := range []int64{idAdmin, idSofi} {
		if !strings.Contains(cuerpo, fmt.Sprintf(`href="/admin/usuarios/%d"`, id)) {
			t.Errorf("missing link to /admin/usuarios/%d", id)
		}
	}
}
