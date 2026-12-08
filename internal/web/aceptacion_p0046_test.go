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

// marcadaP46 dice si el <input> con ese name lleva "checked".
func marcadaP46(cuerpo, name string) (existe, marcada bool) {
	for _, tag := range etiquetaInputP46.FindAllString(cuerpo, -1) {
		if strings.Contains(tag, `name="`+name+`"`) {
			return true, strings.Contains(tag, "checked")
		}
	}
	return false, false
}

// seleccionadaP46 dice si la <option> con ese value lleva "selected".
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
		t.Fatalf("cuenta %s: ok=%t err=%v", usuario, ok, err)
	}
	return c
}

func formP46(rol, admin, solicitar, auto, activa string) url.Values {
	return url.Values{"rol": {rol}, "administrar": {admin}, "solicitar": {solicitar}, "auto_aprobar": {auto}, "activa": {activa}}
}

// CA-1: GET con valores guardados, 404 con id inexistente, 403 para rol usuario (GET y POST).
func TestAceptacionP46CA1FormularioYPermiso(t *testing.T) {
	e := montarP29(t)
	ckAdmin := e.sesion(t)
	// sofi: solicitar=1, administrar=1 (cuentaP36 usa solicitar, administrar), auto_aprobar=0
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
		t.Errorf("el formulario no muestra el usuario")
	}
	for name, quiere := range map[string]bool{"administrar": true, "solicitar": false, "auto_aprobar": true, "activa": true} {
		existe, marcada := marcadaP46(cuerpo, name)
		if !existe || marcada != quiere {
			t.Errorf("casilla %s: existe=%t marcada=%t, quería marcada=%t", name, existe, marcada, quiere)
		}
	}
	if !seleccionadaP46(cuerpo, "usuario") {
		t.Errorf("el rol actual (usuario) no está seleccionado")
	}

	if r, _ := e.get(t, "/admin/usuarios/999999", ckAdmin); r.StatusCode != http.StatusNotFound {
		t.Errorf("id inexistente: %d, quería 404", r.StatusCode)
	}

	if r, _ := e.get(t, fmt.Sprintf("/admin/usuarios/%d", idSofi), ckSofi); r.StatusCode != http.StatusForbidden {
		t.Errorf("GET como sofi: %d, quería 403", r.StatusCode)
	}
	if st, _, _ := postP46(t, e, ckSofi, idSofi, "", formP46("admin", "1", "1", "1", "1")); st != http.StatusForbidden {
		t.Errorf("POST como sofi: %d, quería 403", st)
	}
	if cuentaDeP46(t, e, "sofi").Rol != "usuario" {
		t.Error("sofi no debería haber cambiado de rol")
	}
}

// CA-2: guardar, redirigir, GET posterior, rol admin fuerza casillas, Origin ajeno 403.
func TestAceptacionP46CA2Guardar(t *testing.T) {
	e := montarP29(t)
	ckAdmin := e.sesion(t)
	id, _ := cuentaP36(t, e, "sofi", false, false)

	st, h, _ := postP46(t, e, ckAdmin, id, "", formP46("usuario", "1", "0", "1", "1"))
	if st != http.StatusSeeOther || h.Get("Location") != "/admin/usuarios" {
		t.Fatalf("POST: %d Location=%q", st, h.Get("Location"))
	}
	c := cuentaDeP46(t, e, "sofi")
	if c.Rol != "usuario" || !c.Administrar || c.Solicitar || !c.AutoAprobar || !c.Activa {
		t.Errorf("cuenta guardada = %+v", c)
	}
	_, cuerpo := e.get(t, fmt.Sprintf("/admin/usuarios/%d", id), ckAdmin)
	for name, quiere := range map[string]bool{"administrar": true, "solicitar": false, "auto_aprobar": true} {
		if _, marcada := marcadaP46(cuerpo, name); marcada != quiere {
			t.Errorf("GET posterior, casilla %s marcada=%t, quería %t", name, marcada, quiere)
		}
	}

	// rol=admin fuerza las tres casillas aunque lleguen desmarcadas.
	if st, _, _ := postP46(t, e, ckAdmin, id, "", formP46("admin", "0", "0", "0", "1")); st != http.StatusSeeOther {
		t.Fatalf("POST rol admin: %d", st)
	}
	c = cuentaDeP46(t, e, "sofi")
	if c.Rol != "admin" || !c.Administrar || !c.Solicitar || !c.AutoAprobar {
		t.Errorf("rol admin sin las tres casillas: %+v", c)
	}

	// Origin ajeno: 403 y sin cambios.
	st, _, _ = postP46(t, e, ckAdmin, id, "http://evil.example", formP46("usuario", "0", "0", "0", "0"))
	if st != http.StatusForbidden {
		t.Errorf("Origin ajeno: %d, quería 403", st)
	}
	c2 := cuentaDeP46(t, e, "sofi")
	if c2.Rol != "admin" || !c2.Activa {
		t.Errorf("Origin ajeno cambió la cuenta: %+v", c2)
	}
}

// CA-3: desactivar cierra todas las sesiones y bloquea el login.
func TestAceptacionP46CA3Desactivar(t *testing.T) {
	e := montarP29(t)
	ckAdmin := e.sesion(t)
	id, ck1 := cuentaP36(t, e, "sofi", false, false)
	r, _ := e.login(t, "sofi", "clave36")
	if len(r.Cookies()) != 1 {
		t.Fatalf("segundo login: %d cookies", len(r.Cookies()))
	}
	ck2 := r.Cookies()[0]
	for _, ck := range []*http.Cookie{ck1, ck2} {
		if r, _ := e.get(t, "/", ck); esRedirigeALogin(r) {
			t.Fatal("la sesión de sofi debería ser válida antes de desactivar")
		}
	}

	if st, _, _ := postP46(t, e, ckAdmin, id, "", formP46("usuario", "0", "1", "0", "0")); st != http.StatusSeeOther {
		t.Fatalf("desactivar: %d", st)
	}
	for _, ck := range []*http.Cookie{ck1, ck2} {
		if _, _, ok := e.a.Sesion(ck.Value); ok {
			t.Error("la sesión anterior sigue existiendo en la base")
		}
		if r, _ := e.get(t, "/", ck); !esRedirigeALogin(r) {
			t.Errorf("cookie anterior no redirige al login: %d %q", r.StatusCode, r.Header.Get("Location"))
		}
	}
	if r, _ := e.login(t, "sofi", "clave36"); len(r.Cookies()) != 0 {
		t.Errorf("login de cuenta desactivada abrió sesión (%d)", r.StatusCode)
	}
}

// CA-4: no se deja el sistema sin admin activo; con otro admin activo se acepta.
func TestAceptacionP46CA4UltimoAdmin(t *testing.T) {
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
				t.Fatalf("estado %d, quería 400", st)
			}
			if !strings.Contains(strings.ToLower(cuerpo), "admin") {
				t.Errorf("sin mensaje que explique la regla: %q", cuerpo)
			}
			if after := cuentaDeP46(t, e, "admin"); after != admin {
				t.Errorf("la cuenta cambió: antes %+v después %+v", admin, after)
			}

			// Con una segunda cuenta admin activa se acepta.
			h, _ := bcrypt.GenerateFromPassword([]byte("otra"), bcrypt.MinCost)
			if _, err := e.st.CrearCuenta(store.Cuenta{Usuario: "otro", Hash: string(h), Rol: "admin",
				Administrar: true, Solicitar: true, AutoAprobar: true, Activa: true, Creada: time.Now().Unix()}); err != nil {
				t.Fatal(err)
			}
			if st, _, _ := postP46(t, e, ck, admin.ID, "", c.datos); st != http.StatusSeeOther {
				t.Errorf("con segundo admin: %d, quería 303", st)
			}
		})
	}
}

// CA-5: la lista enlaza cada cuenta a su formulario.
func TestAceptacionP46CA5EnlacesEnLista(t *testing.T) {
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
			t.Errorf("falta el enlace a /admin/usuarios/%d", id)
		}
	}
}
