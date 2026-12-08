package assets

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	comentarioP67 = regexp.MustCompile(`(?s)/\*.*?\*/`)
	selectorP67   = regexp.MustCompile(`([^{}]+)\{`)
	claseP67      = regexp.MustCompile(`\.[\w-]+`)
	usoVarP67     = regexp.MustCompile(`var\(\s*(--[\w-]+)`)
	defVarP67     = regexp.MustCompile(`(--[\w-]+)\s*:`)
	colorP67      = regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(`)
	anchoP67      = regexp.MustCompile(`(?:^|[;{\s])(?:min-)?width:\s*(\d+(?:\.\d+)?)px`)
)

// infraccionesP67 devuelve las infracciones de estilo de css; makuCSS aporta las variables definidas.
func infraccionesP67(css, makuCSS string) []string {
	css = comentarioP67.ReplaceAllString(css, "")
	var inf []string
	for _, m := range selectorP67.FindAllStringSubmatch(css, -1) {
		for _, sel := range strings.Split(m[1], ",") {
			sel = strings.TrimSpace(sel)
			if strings.HasPrefix(sel, "@") {
				continue
			}
			clases := claseP67.FindAllString(sel, -1)
			ok := len(clases) > 0
			for _, c := range clases {
				ok = ok && strings.HasPrefix(c, ".mk-")
			}
			if !ok {
				inf = append(inf, "selector: "+sel)
			}
		}
	}
	definidas := map[string]bool{}
	for _, m := range defVarP67.FindAllStringSubmatch(makuCSS, -1) {
		definidas[m[1]] = true
	}
	for _, m := range usoVarP67.FindAllStringSubmatch(css, -1) {
		if !definidas[m[1]] {
			inf = append(inf, "variable: "+m[1])
		}
	}
	if c := colorP67.FindString(css); c != "" {
		inf = append(inf, "color: "+c)
	}
	for _, m := range anchoP67.FindAllStringSubmatch(css, -1) {
		if v, _ := strconv.ParseFloat(m[1], 64); v > 358 {
			inf = append(inf, "ancho: "+m[1])
		}
	}
	return inf
}

func TestInfraccionesSolicitarCSSP67(t *testing.T) {
	maku := ":root { --ink:#fff; }"
	casos := []struct{ nombre, css, quiere string }{
		{"selector", ".otra { color:var(--ink); }", "selector"},
		{"selector sin clase", ".mk-a, body { color:var(--ink); }", "selector"},
		{"variable", ".mk-a { color:var(--nada); }", "variable"},
		{"color hex", ".mk-a { color:#abc; }", "color"},
		{"color rgb", ".mk-a { color:rgb(1,2,3); }", "color"},
		{"ancho", ".mk-a { width:400px; }", "ancho"},
		{"min-width", ".mk-a { min-width:359px; }", "ancho"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			inf := infraccionesP67(c.css, maku)
			if len(inf) != 1 || !strings.HasPrefix(inf[0], c.quiere) {
				t.Errorf("infracciones = %v, quería una de %q", inf, c.quiere)
			}
		})
	}
	if inf := infraccionesP67("span.mk-a, .mk-b { color:var(--ink); width:358px; }", maku); len(inf) != 0 {
		t.Errorf("css válido con infracciones: %v", inf)
	}
}

func TestSolicitarCSSReglasP67(t *testing.T) {
	b, err := FS.ReadFile("static/solicitar.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(b)
	compacto := strings.Join(strings.Fields(css), "")
	for _, s := range []string{"repeat(auto-fill,minmax(", "@media(max-width:480px)"} {
		if !strings.Contains(compacto, s) {
			t.Errorf("solicitar.css no contiene %q", s)
		}
	}
	if _, ok := cuerpoRegla(css, ".mk-sol-enlace:focus-visible"); !ok {
		t.Error("falta .mk-sol-enlace:focus-visible")
	}
	if inf := infraccionesP67(css, leerCSS(t)); len(inf) > 0 {
		t.Error(fmt.Sprint("solicitar.css incumple: ", inf))
	}
}
