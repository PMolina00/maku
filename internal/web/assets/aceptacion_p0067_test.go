package assets

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// CA-8: contenido de solicitar.css (reglas obligatorias y sin colores literales ni anchos grandes).
func TestAceptacionP67CA8HojaSolicitar(t *testing.T) {
	b, err := os.ReadFile("static/solicitar.css")
	if err != nil {
		t.Fatal(err)
	}
	css := strings.Join(strings.Fields(string(b)), " ")
	compacto := strings.NewReplacer(" ", "").Replace(css)

	for _, s := range []string{"repeat(auto-fill,minmax(", "@media(max-width:480px)", ".mk-sol-enlace:focus-visible"} {
		if !strings.Contains(compacto, s) {
			t.Errorf("solicitar.css no contiene %q", s)
		}
	}
	if !strings.HasPrefix(URLSolicitarCSS, "/assets/solicitar.css") {
		t.Errorf("URLSolicitarCSS = %q", URLSolicitarCSS)
	}
	if re := regexp.MustCompile(`#[0-9a-fA-F]{3,8}\b|rgba?\(|hsla?\(`); re.MatchString(css) {
		t.Errorf("solicitar.css contiene un color literal: %q", re.FindString(css))
	}
	for _, m := range regexp.MustCompile(`(?:^|[;{\s])(?:min-)?width:\s*(\d+(?:\.\d+)?)px`).FindAllStringSubmatch(css, -1) {
		if v, _ := strconv.ParseFloat(m[1], 64); v > 358 {
			t.Errorf("ancho mayor de 358px: %q", m[0])
		}
	}
}
