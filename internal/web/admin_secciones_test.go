package web

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var (
	rutasSecciones = []string{"/admin", "/admin/solicitudes", "/admin/usuarios", "/admin/conexiones"}
	textosNav      = []string{"Library and scan", "Requests", "Users", "Connections"}
	reNavSecciones = regexp.MustCompile(`(?s)<nav class="mk-admin-secciones"[^>]*>(.*?)</nav>`)
	reEnlaceNav    = regexp.MustCompile(`(?s)<a ([^>]*)>(.*?)</a>`)
)

// navSecciones returns the page and the links ("href|text|attributes") of the sections nav.
func navSecciones(t *testing.T, e *entornoP29, ruta string, ck *http.Cookie) (string, []string) {
	t.Helper()
	r, cuerpo := e.get(t, ruta, ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", ruta, r.StatusCode)
	}
	m := reNavSecciones.FindStringSubmatch(cuerpo)
	if m == nil {
		t.Fatalf("GET %s: missing the sections nav", ruta)
	}
	if strings.Contains(m[1], "/cuenta") || strings.Contains(m[1], "My account") {
		t.Errorf("GET %s: the nav must not carry My account", ruta)
	}
	var out []string
	for _, a := range reEnlaceNav.FindAllStringSubmatch(m[1], -1) {
		out = append(out, a[1]+"|"+strings.TrimSpace(a[2]))
	}
	return cuerpo, out
}

func TestAdminSeccionesAdmin(t *testing.T) {
	e := montarP29(t)
	ck := e.sesion(t)
	for _, ruta := range rutasSecciones {
		t.Run(ruta, func(t *testing.T) {
			cuerpo, enlaces := navSecciones(t, e, ruta, ck)
			if len(enlaces) != 4 {
				t.Fatalf("links: %d", len(enlaces))
			}
			activos := 0
			for i, en := range enlaces {
				if !strings.Contains(en, `href="`+rutasSecciones[i]+`"`) || !strings.HasSuffix(en, "|"+textosNav[i]) {
					t.Errorf("link %d: %q", i, en)
				}
				if strings.Contains(en, `aria-current="page"`) && strings.Contains(en, `class="on"`) {
					activos++
					if rutasSecciones[i] != ruta {
						t.Errorf("active %s in %s", rutasSecciones[i], ruta)
					}
				}
			}
			if activos != 1 {
				t.Errorf("active: %d", activos)
			}
			if ruta == "/admin" && (!strings.Contains(cuerpo, "Dashboard") || strings.Contains(cuerpo, "mk-admin-enlaces")) {
				t.Error("/admin: missing Panel or extra mk-admin-enlaces")
			}
		})
	}
}

func TestAdminSeccionesGestorSinUsuarios(t *testing.T) {
	e := montarP29(t)
	_, ck := cuentaP36(t, e, "gema2", false, true)
	for _, ruta := range []string{"/admin", "/admin/solicitudes", "/admin/conexiones"} {
		t.Run(ruta, func(t *testing.T) {
			_, enlaces := navSecciones(t, e, ruta, ck)
			if len(enlaces) != 3 {
				t.Fatalf("links: %d", len(enlaces))
			}
			for _, en := range enlaces {
				if strings.Contains(en, "/admin/usuarios") || strings.Contains(en, "Users") {
					t.Errorf("Users must not be visible: %q", en)
				}
			}
		})
	}
}
