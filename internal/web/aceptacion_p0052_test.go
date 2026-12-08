package web

import (
	"net/http"
	"strings"
	"testing"
)

// Pruebas de aceptación P-0052: enlaces de navegación según el visitante.

const (
	nombrePerfilP52 = "Marta"
	colorPerfilP52  = "#3366cc"
)

// paginaP52 hace GET y exige 200.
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

// adminP52 inicia sesión como admin y le da nombre y color al perfil activo.
func adminP52(t *testing.T, e *entornoP29) *http.Cookie {
	t.Helper()
	ck := e.sesion(t)
	c, ok, err := e.st.CuentaPorUsuario("admin")
	if err != nil || !ok {
		t.Fatalf("cuenta admin: %v %t", err, ok)
	}
	ps, err := e.st.PerfilesDe(c.ID)
	if err != nil || len(ps) == 0 {
		t.Fatalf("perfiles admin: %v (%d)", err, len(ps))
	}
	if err := e.st.EditarPerfil(ps[0].ID, nombrePerfilP52, colorPerfilP52); err != nil {
		t.Fatal(err)
	}
	return ck
}

// CA-1: perfil activo con su color enlazado a /perfiles, Mi cuenta y Salir.
func TestAceptacionP52CA1BarraSuperior(t *testing.T) {
	e := montarP29(t)
	ck := adminP52(t, e)
	cuerpo := paginaP52(t, e, "/", ck)
	if !hrefP52(cuerpo, "/perfiles") {
		t.Error("falta el enlace a /perfiles")
	}
	if !strings.Contains(cuerpo, nombrePerfilP52) {
		t.Error("falta el nombre del perfil activo")
	}
	if !strings.Contains(cuerpo, "3366cc") {
		t.Error("falta el color del perfil")
	}
	if !hrefP52(cuerpo, "/cuenta") || !strings.Contains(cuerpo, "Mi cuenta") {
		t.Error("falta el enlace Mi cuenta")
	}
	if !strings.Contains(cuerpo, "Salir") || !strings.Contains(cuerpo, "/logout") {
		t.Error("falta el control Salir")
	}
}

// CA-2: Solicitar y Mis solicitudes solo con la casilla solicitar; Solicitar en la barra inferior.
func TestAceptacionP52CA2Solicitar(t *testing.T) {
	e := montarP29(t)
	_, con := cuentaP36(t, e, "ana", true, false)
	cuerpo := paginaP52(t, e, "/", con)
	if !hrefP52(cuerpo, "/solicitar") || !hrefP52(cuerpo, "/solicitudes") {
		t.Error("con solicitar faltan /solicitar o /solicitudes")
	}
	i := strings.LastIndex(cuerpo, "dp-tabbar")
	if i < 0 || !hrefP52(cuerpo[i:], "/solicitar") {
		t.Error("falta Solicitar en la barra inferior")
	}

	_, sin := cuentaP36(t, e, "beto", false, false)
	cuerpo = paginaP52(t, e, "/", sin)
	if hrefP52(cuerpo, "/solicitar") || hrefP52(cuerpo, "/solicitudes") {
		t.Error("sin solicitar no deben aparecer /solicitar ni /solicitudes")
	}
}

// CA-3: /admin enlaza a Solicitudes y, solo para admin, a Usuarios.
func TestAceptacionP52CA3Admin(t *testing.T) {
	e := montarP29(t)
	cuerpo := paginaP52(t, e, "/admin", e.sesion(t))
	if !hrefP52(cuerpo, "/admin/solicitudes") || !hrefP52(cuerpo, "/admin/usuarios") {
		t.Error("admin debe ver /admin/solicitudes y /admin/usuarios")
	}

	_, gestor := cuentaP36(t, e, "gema", false, true)
	cuerpo = paginaP52(t, e, "/admin", gestor)
	if !hrefP52(cuerpo, "/admin/solicitudes") {
		t.Error("falta /admin/solicitudes con administrar=1")
	}
	if strings.Contains(cuerpo, "/admin/usuarios") {
		t.Error("no debe haber enlace a /admin/usuarios sin rol admin")
	}
}

// CA-4: "¿Quién mira?" enlaza a Administrar perfiles.
func TestAceptacionP52CA4AdministrarPerfiles(t *testing.T) {
	e := montarP29(t)
	cuerpo := paginaP52(t, e, "/perfiles", e.sesion(t))
	if !hrefP52(cuerpo, "/perfiles/administrar") || !strings.Contains(cuerpo, "Administrar perfiles") {
		t.Error("falta el enlace Administrar perfiles")
	}
}

// CA-5: dos sesiones sobre la misma página ven solo sus enlaces.
func TestAceptacionP52CA5AdminVsSinCasillas(t *testing.T) {
	e := montarP29(t)
	admin := adminP52(t, e)
	_, sin := cuentaP36(t, e, "nico", false, false)

	ca := paginaP52(t, e, "/", admin)
	for _, r := range []string{"/perfiles", "/cuenta", "/solicitar", "/solicitudes"} {
		if !hrefP52(ca, r) {
			t.Errorf("admin: falta %s", r)
		}
	}
	if !strings.Contains(ca, "Salir") {
		t.Error("admin: falta Salir")
	}

	cs := paginaP52(t, e, "/", sin)
	for _, r := range []string{"/perfiles", "/cuenta"} {
		if !hrefP52(cs, r) {
			t.Errorf("sin casillas: falta %s", r)
		}
	}
	if !strings.Contains(cs, "Salir") {
		t.Error("sin casillas: falta Salir")
	}
	for _, r := range []string{"/solicitar", "/solicitudes"} {
		if hrefP52(cs, r) {
			t.Errorf("sin casillas: no debe ver %s", r)
		}
	}
}
