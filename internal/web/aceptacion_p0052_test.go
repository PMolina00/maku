package web

import (
	"net/http"
	"strings"
	"testing"
)

// Acceptance tests: navigation links depending on the visitor.

const (
	nombrePerfilP52 = "Marta"
	colorPerfilP52  = "#3366cc"
)

// paginaP52 does a GET and requires 200.
func paginaP52(t *testing.T, e *entornoP29, ruta string, ck *http.Cookie) string {
	t.Helper()
	r, cuerpo := e.get(t, ruta, ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", ruta, r.StatusCode)
	}
	return cuerpo
}

func hrefP52(cuerpo, ruta string) bool {
	return strings.Contains(cuerpo, `href="`+ruta+`"`)
}

// adminP52 logs in as admin and gives the active profile a name and color.
func adminP52(t *testing.T, e *entornoP29) *http.Cookie {
	t.Helper()
	ck := e.sesion(t)
	c, ok, err := e.st.CuentaPorUsuario("admin")
	if err != nil || !ok {
		t.Fatalf("admin account: %v %t", err, ok)
	}
	ps, err := e.st.PerfilesDe(c.ID)
	if err != nil || len(ps) == 0 {
		t.Fatalf("admin profiles: %v (%d)", err, len(ps))
	}
	if err := e.st.EditarPerfil(ps[0].ID, nombrePerfilP52, colorPerfilP52); err != nil {
		t.Fatal(err)
	}
	return ck
}

// Active profile with its color linking to /perfiles, My account and Sign out.
func TestAceptacionBarraSuperior(t *testing.T) {
	e := montarP29(t)
	ck := adminP52(t, e)
	cuerpo := paginaP52(t, e, "/", ck)
	if !hrefP52(cuerpo, "/perfiles") {
		t.Error("missing link to /perfiles")
	}
	if !strings.Contains(cuerpo, nombrePerfilP52) {
		t.Error("missing the active profile name")
	}
	if !strings.Contains(cuerpo, "3366cc") {
		t.Error("missing the profile color")
	}
	if !hrefP52(cuerpo, "/cuenta") || !strings.Contains(cuerpo, "My account") {
		t.Error("missing the My account link")
	}
	if !strings.Contains(cuerpo, "Sign out") || !strings.Contains(cuerpo, "/logout") {
		t.Error("missing the sign-out control")
	}
}

// Request and My requests only with the solicitar checkbox; Request in the bottom bar.
func TestAceptacionSolicitar(t *testing.T) {
	e := montarP29(t)
	_, con := cuentaP36(t, e, "ana", true, false)
	cuerpo := paginaP52(t, e, "/", con)
	if !hrefP52(cuerpo, "/solicitar") || !hrefP52(cuerpo, "/solicitudes") {
		t.Error("with solicitar, /solicitar or /solicitudes are missing")
	}
	i := strings.LastIndex(cuerpo, "dp-tabbar")
	if i < 0 || !hrefP52(cuerpo[i:], "/solicitar") {
		t.Error("missing Request in the bottom bar")
	}

	_, sin := cuentaP36(t, e, "beto", false, false)
	cuerpo = paginaP52(t, e, "/", sin)
	if hrefP52(cuerpo, "/solicitar") || hrefP52(cuerpo, "/solicitudes") {
		t.Error("without solicitar, /solicitar and /solicitudes must not appear")
	}
}

// /admin links to Requests and, for admin only, to Users.
func TestAceptacionAdmin(t *testing.T) {
	e := montarP29(t)
	cuerpo := paginaP52(t, e, "/admin", e.sesion(t))
	if !hrefP52(cuerpo, "/admin/solicitudes") || !hrefP52(cuerpo, "/admin/usuarios") {
		t.Error("admin must see /admin/solicitudes and /admin/usuarios")
	}

	_, gestor := cuentaP36(t, e, "gema", false, true)
	cuerpo = paginaP52(t, e, "/admin", gestor)
	if !hrefP52(cuerpo, "/admin/solicitudes") {
		t.Error("missing /admin/solicitudes with administrar=1")
	}
	if strings.Contains(cuerpo, "/admin/usuarios") {
		t.Error("there must be no link to /admin/usuarios without the admin role")
	}
}

// "Who is watching?" links to Manage profiles.
func TestAceptacionAdministrarPerfiles(t *testing.T) {
	e := montarP29(t)
	cuerpo := paginaP52(t, e, "/perfiles", e.sesion(t))
	if !hrefP52(cuerpo, "/perfiles/administrar") || !strings.Contains(cuerpo, "Manage profiles") {
		t.Error("missing the Manage profiles link")
	}
}

// Two sessions on the same page see only their own links.
func TestAceptacionAdminVsSinCasillas(t *testing.T) {
	e := montarP29(t)
	admin := adminP52(t, e)
	_, sin := cuentaP36(t, e, "nico", false, false)

	ca := paginaP52(t, e, "/", admin)
	for _, r := range []string{"/perfiles", "/cuenta", "/solicitar", "/solicitudes"} {
		if !hrefP52(ca, r) {
			t.Errorf("admin: missing %s", r)
		}
	}
	if !strings.Contains(ca, "Sign out") {
		t.Error("admin: missing sign-out link")
	}

	cs := paginaP52(t, e, "/", sin)
	for _, r := range []string{"/perfiles", "/cuenta"} {
		if !hrefP52(cs, r) {
			t.Errorf("without checkboxes: missing %s", r)
		}
	}
	if !strings.Contains(cs, "Sign out") {
		t.Error("without checkboxes: missing sign-out link")
	}
	for _, r := range []string{"/solicitar", "/solicitudes"} {
		if hrefP52(cs, r) {
			t.Errorf("without checkboxes: must not see %s", r)
		}
	}
}
