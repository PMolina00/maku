package assets

import (
	"strings"
	"testing"
)

// Las reglas de la barra de secciones usan solo variables del tema (sin colores fijos) y viven en el bloque final.
func TestAdminSeccionesCSSSoloVariablesYAlFinal(t *testing.T) {
	b, err := FS.ReadFile("static/maku.css")
	if err != nil {
		t.Fatalf("no se pudo leer maku.css: %v", err)
	}
	css := string(b)
	i := strings.Index(css, ".mk-admin-secciones")
	if i < 0 {
		t.Fatal("no hay reglas .mk-admin-secciones")
	}
	if p := strings.Index(css, ".mk-perfiles"); p < 0 || i < p {
		t.Error("las reglas .mk-admin-secciones deben ir después del bloque .mk-perfiles")
	}
	for _, mal := range []string{"#", "rgb(", "rgba("} {
		if strings.Contains(css[i:], mal) {
			t.Errorf("el bloque usa un color fijo (%q); usa var(--x)", mal)
		}
	}
}
