package assets

import (
	"regexp"
	"strings"
	"testing"
)

func leerCSS(t *testing.T) string {
	t.Helper()
	b, err := FS.ReadFile("static/maku.css")
	if err != nil {
		t.Fatalf("no se pudo leer maku.css: %v", err)
	}
	return string(b)
}

// cuerpoRegla devuelve el contenido de la primera regla cuyo selector es exactamente sel.
func cuerpoRegla(css, sel string) (string, bool) {
	re := regexp.MustCompile(`(?:^|[}\s,])` + regexp.QuoteMeta(sel) + `\s*\{([^}]*)\}`)
	m := re.FindStringSubmatch(css)
	if m == nil {
		return "", false
	}
	return m[1], true
}

func propiedad(cuerpo, prop string) string {
	re := regexp.MustCompile(`(?:^|[;\s])` + regexp.QuoteMeta(prop) + `\s*:\s*([^;]+)`)
	m := re.FindStringSubmatch(cuerpo)
	if m == nil {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// CA-1, CA-2, CA-3: existen las reglas de las pantallas nuevas y los 5 estados tienen colores distintos.
func TestAceptacionCSSPantallasNuevas(t *testing.T) {
	css := leerCSS(t)
	for _, sel := range []string{
		".mk-perfiles", ".mk-perfil", ".mk-perfil-btn", ".mk-tabla", ".mk-form",
		".mk-perfil-edicion", ".mk-sol-lista", ".mk-sol-res", ".mk-estado",
	} {
		if !regexp.MustCompile(regexp.QuoteMeta(sel) + `[\s,{:.\[>]`).MatchString(css) {
			t.Errorf("falta regla para %s", sel)
		}
	}
	vistos := map[string]string{}
	for _, e := range []string{"pendiente", "enviada", "disponible", "rechazada", "fallida"} {
		sel := ".mk-estado-" + e
		cuerpo, ok := cuerpoRegla(css, sel)
		if !ok {
			t.Errorf("falta regla %s", sel)
			continue
		}
		par := propiedad(cuerpo, "color") + "|" + propiedad(cuerpo, "background")
		if par == "|" {
			par = propiedad(cuerpo, "color") + "|" + propiedad(cuerpo, "background-color")
		}
		if par == "|" {
			t.Errorf("%s no define color ni fondo", sel)
		}
		if otro, dup := vistos[par]; dup {
			t.Errorf("%s repite colores de %s: %s", sel, otro, par)
		}
		vistos[par] = sel
	}
}

// CA-5: el bloque nuevo solo usa var(--x) ya definidas, sin hex, rgb ni hsl.
func TestAceptacionCSSSoloVariablesDelTema(t *testing.T) {
	css := leerCSS(t)
	i := strings.Index(css, ".mk-perfiles")
	if i < 0 {
		t.Fatal("no se encuentra el bloque nuevo (.mk-perfiles)")
	}
	nuevo := css[i:]
	literal := regexp.MustCompile(`(?i)#[0-9a-f]{3,8}\b|\brgba?\(|\bhsla?\(`)
	for _, m := range regexp.MustCompile(`[^{}]*\{([^{}]*)\}`).FindAllStringSubmatch(nuevo, -1) {
		for _, decl := range strings.Split(m[1], ";") {
			p, v, ok := strings.Cut(decl, ":")
			if !ok {
				continue
			}
			p = strings.TrimSpace(p)
			if strings.HasPrefix(p, "--") {
				t.Errorf("variable nueva definida en el bloque nuevo: %s", p)
			}
			if regexp.MustCompile(`color|background|border|shadow`).MatchString(p) && literal.MatchString(v) {
				t.Errorf("valor literal de color en %q: %s", p, strings.TrimSpace(v))
			}
		}
	}
	definidas := map[string]bool{}
	for _, m := range regexp.MustCompile(`(--[a-zA-Z0-9-]+)\s*:`).FindAllStringSubmatch(css, -1) {
		definidas[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`var\(\s*(--[a-zA-Z0-9-]+)`).FindAllStringSubmatch(nuevo, -1) {
		if !definidas[m[1]] {
			t.Errorf("variable sin definir en el tema: %s", m[1])
		}
	}
}
