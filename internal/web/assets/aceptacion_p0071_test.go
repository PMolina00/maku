package assets

import (
	"regexp"
	"strings"
	"testing"
)

// CA-4 (P-0071): reglas .mk-admin-secciones al final de maku.css.
func TestAceptacionP71CSSBarraSecciones(t *testing.T) {
	b, err := FS.ReadFile("static/maku.css")
	if err != nil {
		t.Fatalf("no se pudo leer maku.css: %v", err)
	}
	css := string(b)
	i := strings.Index(css, ".mk-admin-secciones")
	if i < 0 {
		t.Fatal("no hay reglas .mk-admin-secciones")
	}
	bloque := css[i:]
	compacto := strings.Join(strings.Fields(bloque), " ")

	if !strings.Contains(compacto, "overflow-x:auto") && !strings.Contains(compacto, "overflow-x: auto") &&
		!strings.Contains(compacto, "flex-wrap:wrap") && !strings.Contains(compacto, "flex-wrap: wrap") {
		t.Error("la fila debe tener overflow-x: auto o flex-wrap: wrap")
	}
	if !regexp.MustCompile(`\.mk-admin-secciones[^{}]*\.on[^{}]*\{`).MatchString(bloque) {
		t.Error("falta regla para el enlace .on")
	}
	if !regexp.MustCompile(`\.mk-admin-secciones[^{}]*:focus-visible[^{}]*\{`).MatchString(bloque) {
		t.Error("falta :focus-visible para los enlaces")
	}
	for _, m := range regexp.MustCompile(`(?:^|[;{\s])(?:min-)?width\s*:\s*(\d+)px`).FindAllStringSubmatch(bloque, -1) {
		if len(m[1]) > 3 || (len(m[1]) == 3 && m[1] > "390") {
			t.Errorf("ancho fijo mayor de 390px: %s", m[0])
		}
	}
}
