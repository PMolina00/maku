package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestNavegacionAdminEnlaces checks the /admin links: Users only for the admin role.
func TestNavegacionAdminEnlaces(t *testing.T) {
	e := montarP29(t)
	_, gestor := cuentaP36(t, e, "gestora", false, true)
	casos := []struct {
		nombre   string
		ck       *http.Cookie
		usuarios bool
	}{
		{"admin", e.sesion(t), true},
		{"administrar=1", gestor, false},
	}
	for _, c := range casos {
		r, cuerpo := e.get(t, "/admin", c.ck)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s: GET /admin: %d", c.nombre, r.StatusCode)
		}
		if !strings.Contains(cuerpo, `href="/admin/solicitudes"`) {
			t.Errorf("%s: missing /admin/solicitudes", c.nombre)
		}
		if got := strings.Contains(cuerpo, "/admin/usuarios"); got != c.usuarios {
			t.Errorf("%s: link to /admin/usuarios = %t", c.nombre, got)
		}
	}
}

// TestNavegacionQuienMiraAdministrar checks the Manage profiles link on the profile chooser.
func TestNavegacionQuienMiraAdministrar(t *testing.T) {
	e := montarP29(t)
	r, cuerpo := e.get(t, "/perfiles", e.sesion(t))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /perfiles: %d", r.StatusCode)
	}
	if !strings.Contains(cuerpo, `href="/perfiles/administrar"`) || !strings.Contains(cuerpo, "Manage profiles") {
		t.Error("missing the Manage profiles link")
	}
}

// TestNavegacionSegunVisitante checks the navigation bar of the same page
// with an admin account and with an account without checkboxes.
func TestNavegacionSegunVisitante(t *testing.T) {
	e := montarP29(t)
	_, sin := cuentaP36(t, e, "sincasillas", false, false)
	casos := []struct {
		nombre   string
		ck       *http.Cookie
		enlaces  []string
		ausentes []string
	}{
		{"admin", e.sesion(t), []string{"/perfiles", "/cuenta", "/solicitar", "/solicitudes"}, nil},
		{"sin casillas", sin, []string{"/perfiles", "/cuenta"}, []string{"/solicitar", "/solicitudes"}},
	}
	for _, c := range casos {
		r, cuerpo := e.get(t, "/", c.ck)
		if r.StatusCode != http.StatusOK {
			t.Fatalf("%s: GET /: %d", c.nombre, r.StatusCode)
		}
		if !strings.Contains(cuerpo, "Sign out") {
			t.Errorf("%s: missing sign-out link", c.nombre)
		}
		for _, h := range c.enlaces {
			if !strings.Contains(cuerpo, `href="`+h+`"`) {
				t.Errorf("%s: missing %s", c.nombre, h)
			}
		}
		for _, h := range c.ausentes {
			if strings.Contains(cuerpo, `href="`+h+`"`) {
				t.Errorf("%s: must not see %s", c.nombre, h)
			}
		}
		tab := cuerpo[strings.LastIndex(cuerpo, "dp-tabbar"):]
		if got := strings.Contains(tab, `href="/solicitar"`); got != (len(c.ausentes) == 0) {
			t.Errorf("%s: Request in dp-tabbar = %t", c.nombre, got)
		}
	}
}
