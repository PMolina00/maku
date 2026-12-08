package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestNavegacionAdminEnlaces comprueba los enlaces de /admin: Usuarios solo para el rol admin.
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
			t.Errorf("%s: falta /admin/solicitudes", c.nombre)
		}
		if got := strings.Contains(cuerpo, "/admin/usuarios"); got != c.usuarios {
			t.Errorf("%s: enlace a /admin/usuarios = %t", c.nombre, got)
		}
	}
}

// TestNavegacionQuienMiraAdministrar comprueba el enlace a Administrar perfiles en "¿Quién mira?".
func TestNavegacionQuienMiraAdministrar(t *testing.T) {
	e := montarP29(t)
	r, cuerpo := e.get(t, "/perfiles", e.sesion(t))
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /perfiles: %d", r.StatusCode)
	}
	if !strings.Contains(cuerpo, `href="/perfiles/administrar"`) || !strings.Contains(cuerpo, "Administrar perfiles") {
		t.Error("falta el enlace Administrar perfiles")
	}
}

// TestNavegacionSegunVisitantecomprueba la barra de navegación de la misma página
// con una cuenta admin y con una cuenta sin casillas.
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
		if !strings.Contains(cuerpo, "Salir") {
			t.Errorf("%s: falta Salir", c.nombre)
		}
		for _, h := range c.enlaces {
			if !strings.Contains(cuerpo, `href="`+h+`"`) {
				t.Errorf("%s: falta %s", c.nombre, h)
			}
		}
		for _, h := range c.ausentes {
			if strings.Contains(cuerpo, `href="`+h+`"`) {
				t.Errorf("%s: no debe ver %s", c.nombre, h)
			}
		}
		tab := cuerpo[strings.LastIndex(cuerpo, "dp-tabbar"):]
		if got := strings.Contains(tab, `href="/solicitar"`); got != (len(c.ausentes) == 0) {
			t.Errorf("%s: Solicitar en dp-tabbar = %t", c.nombre, got)
		}
	}
}
