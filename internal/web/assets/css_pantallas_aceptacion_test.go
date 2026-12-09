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
		t.Fatalf("could not read maku.css: %v", err)
	}
	return string(b)
}

// cuerpoRegla returns the contents of the first rule whose selector is exactly sel.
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

// The rules of the screens exist and the 5 states have distinct colors.
func TestAceptacionCSSPantallasNuevas(t *testing.T) {
	css := leerCSS(t)
	for _, sel := range []string{
		".mk-perfiles", ".mk-perfil", ".mk-perfil-btn", ".mk-tabla", ".mk-form",
		".mk-perfil-edicion", ".mk-sol-lista", ".mk-sol-res", ".mk-estado",
	} {
		if !regexp.MustCompile(regexp.QuoteMeta(sel) + `[\s,{:.\[>]`).MatchString(css) {
			t.Errorf("missing rule for %s", sel)
		}
	}
	vistos := map[string]string{}
	for _, e := range []string{"pendiente", "enviada", "disponible", "rechazada", "fallida"} {
		sel := ".mk-estado-" + e
		cuerpo, ok := cuerpoRegla(css, sel)
		if !ok {
			t.Errorf("missing rule %s", sel)
			continue
		}
		par := propiedad(cuerpo, "color") + "|" + propiedad(cuerpo, "background")
		if par == "|" {
			par = propiedad(cuerpo, "color") + "|" + propiedad(cuerpo, "background-color")
		}
		if par == "|" {
			t.Errorf("%s defines no color or background", sel)
		}
		if otro, dup := vistos[par]; dup {
			t.Errorf("%s repeats colors of %s: %s", sel, otro, par)
		}
		vistos[par] = sel
	}
}

// The block only uses already-defined var(--x), no hex, rgb or hsl.
func TestAceptacionCSSSoloVariablesDelTema(t *testing.T) {
	css := leerCSS(t)
	i := strings.Index(css, ".mk-perfiles")
	if i < 0 {
		t.Fatal("the new block (.mk-perfiles) was not found")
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
				t.Errorf("new variable defined in the new block: %s", p)
			}
			if regexp.MustCompile(`color|background|border|shadow`).MatchString(p) && literal.MatchString(v) {
				t.Errorf("literal color value in %q: %s", p, strings.TrimSpace(v))
			}
		}
	}
	definidas := map[string]bool{}
	for _, m := range regexp.MustCompile(`(--[a-zA-Z0-9-]+)\s*:`).FindAllStringSubmatch(css, -1) {
		definidas[m[1]] = true
	}
	for _, m := range regexp.MustCompile(`var\(\s*(--[a-zA-Z0-9-]+)`).FindAllStringSubmatch(nuevo, -1) {
		if !definidas[m[1]] {
			t.Errorf("variable undefined in the theme: %s", m[1])
		}
	}
}
