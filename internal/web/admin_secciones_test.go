package web

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

var (
	rutasSecciones = []string{"/admin", "/admin/solicitudes", "/admin/usuarios", "/admin/conexiones"}
	textosNav      = []string{"Biblioteca y escaneo", "Solicitudes", "Usuarios", "Conexiones"}
	reNavSecciones = regexp.MustCompile(`(?s)<nav class="mk-admin-secciones"[^>]*>(.*?)</nav>`)
	reEnlaceNav    = regexp.MustCompile(`(?s)<a ([^>]*)>(.*?)</a>`)
)

// navSecciones devuelve la página y los enlaces ("href|texto|atributos") del nav de secciones.
func navSecciones(t *testing.T, e *entornoP29, ruta string, ck *http.Cookie) (string, []string) {
	t.Helper()
	r, cuerpo := e.get(t, ruta, ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", ruta, r.StatusCode)
	}
	m := reNavSecciones.FindStringSubmatch(cuerpo)
	if m == nil {
		t.Fatalf("GET %s: falta el nav de secciones", ruta)
	}
	if strings.Contains(m[1], "/cuenta") || strings.Contains(m[1], "Mi cuenta") {
		t.Errorf("GET %s: el nav no debe llevar Mi cuenta", ruta)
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
				t.Fatalf("enlaces: %d", len(enlaces))
			}
			activos := 0
			for i, en := range enlaces {
				if !strings.Contains(en, `href="`+rutasSecciones[i]+`"`) || !strings.HasSuffix(en, "|"+textosNav[i]) {
					t.Errorf("enlace %d: %q", i, en)
				}
				if strings.Contains(en, `aria-current="page"`) && strings.Contains(en, `class="on"`) {
					activos++
					if rutasSecciones[i] != ruta {
						t.Errorf("activo %s en %s", rutasSecciones[i], ruta)
					}
				}
			}
			if activos != 1 {
				t.Errorf("activos: %d", activos)
			}
			if ruta == "/admin" && (!strings.Contains(cuerpo, "Panel") || strings.Contains(cuerpo, "mk-admin-enlaces")) {
				t.Error("/admin: falta Panel o sobra mk-admin-enlaces")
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
				t.Fatalf("enlaces: %d", len(enlaces))
			}
			for _, en := range enlaces {
				if strings.Contains(en, "/admin/usuarios") || strings.Contains(en, "Usuarios") {
					t.Errorf("no debe verse Usuarios: %q", en)
				}
			}
		})
	}
}
