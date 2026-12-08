package web

import (
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// Pruebas de aceptación P-0071: barra de secciones de Administración.

type seccionP71 struct {
	ruta, texto string
}

var seccionesP71 = []seccionP71{
	{"/admin", "Biblioteca y escaneo"},
	{"/admin/solicitudes", "Solicitudes"},
	{"/admin/usuarios", "Usuarios"},
	{"/admin/conexiones", "Conexiones"},
}

var (
	navP71     = regexp.MustCompile(`(?s)<nav class="mk-admin-secciones" aria-label="Secciones de administración">(.*?)</nav>`)
	enlaceP71  = regexp.MustCompile(`(?s)<a\b([^>]*)>(.*?)</a>`)
	hrefP71    = regexp.MustCompile(`href="([^"]*)"`)
	claseOnP71 = regexp.MustCompile(`class="[^"]*\bon\b[^"]*"`)
)

type enlaceNavP71 struct {
	href, texto string
	activo      bool
}

// paginaNavP71 hace GET (exige 200) y devuelve la página, el interior del nav y sus enlaces.
func paginaNavP71(t *testing.T, e *entornoP29, ruta string, ck *http.Cookie) (string, string, []enlaceNavP71) {
	t.Helper()
	r, cuerpo := e.get(t, ruta, ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %d", ruta, r.StatusCode)
	}
	m := navP71.FindStringSubmatch(cuerpo)
	if m == nil {
		t.Fatalf("GET %s: falta el nav mk-admin-secciones", ruta)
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

// CA-1 y CA-2: admin ve las cuatro secciones en orden, solo la propia activa, sin Mi cuenta.
func TestAceptacionP71AdminCuatroSecciones(t *testing.T) {
	e := montarP29(t)
	ck := e.sesion(t)
	for _, s := range seccionesP71 {
		t.Run(s.ruta, func(t *testing.T) {
			cuerpo, nav, enlaces := paginaNavP71(t, e, s.ruta, ck)
			if len(enlaces) != len(seccionesP71) {
				t.Fatalf("enlaces del nav: %d, esperaba %d", len(enlaces), len(seccionesP71))
			}
			activos := 0
			for i, esp := range seccionesP71 {
				if enlaces[i].href != esp.ruta || enlaces[i].texto != esp.texto {
					t.Errorf("enlace %d: %q (%s), esperaba %q (%s)", i, enlaces[i].texto, enlaces[i].href, esp.texto, esp.ruta)
				}
				if enlaces[i].activo {
					activos++
					if esp.ruta != s.ruta {
						t.Errorf("activo %s, esperaba %s", esp.ruta, s.ruta)
					}
				}
			}
			if activos != 1 {
				t.Errorf("enlaces activos: %d, esperaba 1", activos)
			}
			if strings.Count(nav, `aria-current="page"`) != 1 {
				t.Error("debe haber exactamente un aria-current=\"page\" en el nav")
			}
			if strings.Contains(nav, "/cuenta") || strings.Contains(nav, "Mi cuenta") {
				t.Error("el nav no debe contener /cuenta ni Mi cuenta")
			}
			if s.ruta == "/admin" {
				if !strings.Contains(cuerpo, "Panel") {
					t.Error("falta el título Panel")
				}
				if strings.Contains(cuerpo, `class="mk-admin-enlaces"`) {
					t.Error("ya no debe aparecer mk-admin-enlaces")
				}
			}
		})
	}
}

// CA-3: rol usuario con administrar no ve Usuarios en las tres pantallas a las que accede.
func TestAceptacionP71GestorSinUsuarios(t *testing.T) {
	e := montarP29(t)
	_, ck := cuentaP36(t, e, "gema71", false, true)
	esperadas := []seccionP71{seccionesP71[0], seccionesP71[1], seccionesP71[3]}
	for _, s := range esperadas {
		t.Run(s.ruta, func(t *testing.T) {
			_, nav, enlaces := paginaNavP71(t, e, s.ruta, ck)
			if len(enlaces) != len(esperadas) {
				t.Fatalf("enlaces del nav: %d, esperaba %d", len(enlaces), len(esperadas))
			}
			for i, esp := range esperadas {
				if enlaces[i].href != esp.ruta || enlaces[i].texto != esp.texto {
					t.Errorf("enlace %d: %q (%s), esperaba %q (%s)", i, enlaces[i].texto, enlaces[i].href, esp.texto, esp.ruta)
				}
			}
			if strings.Contains(nav, "/admin/usuarios") || strings.Contains(nav, "Usuarios") {
				t.Error("el nav no debe mostrar Usuarios sin rol admin")
			}
		})
	}
}
