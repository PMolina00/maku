package web

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Acceptance tests: Administration sections bar.

type seccionP71 struct {
	ruta, texto string
}

var seccionesP71 = []seccionP71{
	{"/admin", "Library and scan"},
	{"/admin/solicitudes", "Requests"},
	{"/admin/usuarios", "Users"},
	{"/admin/conexiones", "Connections"},
}

var (
	navP71     = regexp.MustCompile(`(?s)<nav class="mk-admin-secciones" aria-label="Admin sections">(.*?)</nav>`)
	enlaceP71  = regexp.MustCompile(`(?s)<a\b([^>]*)>(.*?)</a>`)
	hrefP71    = regexp.MustCompile(`href="([^"]*)"`)
	claseOnP71 = regexp.MustCompile(`class="[^"]*\bon\b[^"]*"`)
)

type enlaceNavP71 struct {
	href, texto string
	activo      bool
}

// paginaNavP71 does a GET (requires 200) and returns the page, the nav interior and its links.
func paginaNavP71(t *testing.T, e *entornoP29, ruta string, ck *http.Cookie) (string, string, []enlaceNavP71) {
	t.Helper()
	r, cuerpo := e.get(t, ruta, ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", ruta, r.StatusCode)
	}
	m := navP71.FindStringSubmatch(cuerpo)
	if m == nil {
		t.Fatalf("GET %s: missing the mk-admin-secciones nav", ruta)
	}
	var enlaces []enlaceNavP71
	for _, a := range enlaceP71.FindAllStringSubmatch(m[1], -1) {
		h := hrefP71.FindStringSubmatch(a[1])
		if h == nil {
			continue
		}
		enlaces = append(enlaces, enlaceNavP71{
			href:   h[1],
			texto:  strings.TrimSpace(a[2]),
			activo: strings.Contains(a[1], `aria-current="page"`) && claseOnP71.MatchString(a[1]),
		})
	}
	return cuerpo, m[1], enlaces
}

// Admin sees the four sections in order, only its own active, without My account.
func TestAceptacionAdminCuatroSecciones(t *testing.T) {
	e := montarP29(t)
	ck := e.sesion(t)
	for _, s := range seccionesP71 {
		t.Run(s.ruta, func(t *testing.T) {
			cuerpo, nav, enlaces := paginaNavP71(t, e, s.ruta, ck)
			if len(enlaces) != len(seccionesP71) {
				t.Fatalf("nav links: %d, want %d", len(enlaces), len(seccionesP71))
			}
			activos := 0
			for i, esp := range seccionesP71 {
				if enlaces[i].href != esp.ruta || enlaces[i].texto != esp.texto {
					t.Errorf("link %d: %q (%s), want %q (%s)", i, enlaces[i].texto, enlaces[i].href, esp.texto, esp.ruta)
				}
				if enlaces[i].activo {
					activos++
					if esp.ruta != s.ruta {
						t.Errorf("active %s, want %s", esp.ruta, s.ruta)
					}
				}
			}
			if activos != 1 {
				t.Errorf("active links: %d, want 1", activos)
			}
			if strings.Count(nav, `aria-current="page"`) != 1 {
				t.Error("there must be exactly one aria-current=\"page\" in the nav")
			}
			if strings.Contains(nav, "/cuenta") || strings.Contains(nav, "My account") {
				t.Error("the nav must not contain /cuenta or My account")
			}
			if s.ruta == "/admin" {
				if !strings.Contains(cuerpo, "Dashboard") {
					t.Error("missing the Panel title")
				}
				if strings.Contains(cuerpo, `class="mk-admin-enlaces"`) {
					t.Error("mk-admin-enlaces must no longer appear")
				}
			}
		})
	}
}

// User role with administrar does not see Users on the three screens it can access.
func TestAceptacionGestorSinUsuarios(t *testing.T) {
	e := montarP29(t)
	_, ck := cuentaP36(t, e, "gema71", false, true)
	esperadas := []seccionP71{seccionesP71[0], seccionesP71[1], seccionesP71[3]}
	for _, s := range esperadas {
		t.Run(s.ruta, func(t *testing.T) {
			_, nav, enlaces := paginaNavP71(t, e, s.ruta, ck)
			if len(enlaces) != len(esperadas) {
				t.Fatalf("nav links: %d, want %d", len(enlaces), len(esperadas))
			}
			for i, esp := range esperadas {
				if enlaces[i].href != esp.ruta || enlaces[i].texto != esp.texto {
					t.Errorf("link %d: %q (%s), want %q (%s)", i, enlaces[i].texto, enlaces[i].href, esp.texto, esp.ruta)
				}
			}
			if strings.Contains(nav, "/admin/usuarios") || strings.Contains(nav, "Users") {
				t.Error("the nav must not show Users without the admin role")
			}
		})
	}
}
