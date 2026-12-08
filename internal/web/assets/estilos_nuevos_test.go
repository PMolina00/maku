package assets

import (
	"regexp"
	"strings"
	"testing"
)

// bloqueNuevo devuelve el CSS anterior al bloque de pantallas nuevas y el propio bloque.
func bloqueNuevo(t *testing.T) (previo, nuevo string) {
	t.Helper()
	b, err := FS.ReadFile("static/maku.css")
	if err != nil {
		t.Fatalf("no se pudo leer maku.css: %v", err)
	}
	css := string(b)
	i := strings.Index(css, ".mk-perfiles")
	if i < 0 {
		t.Fatal("no se encuentra el bloque nuevo")
	}
	return css[:i], css[i:]
}

// El bloque nuevo cuelga del final de las reglas anteriores y solo añade selectores .mk- nuevos.
func TestBloqueNuevoSoloAnade(t *testing.T) {
	previo, nuevo := bloqueNuevo(t)
	ultima := "input[type=search]::-webkit-search-cancel-button { -webkit-appearance:none; appearance:none; display:none; }"
	if !strings.HasSuffix(strings.TrimSpace(regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(previo, "")), ultima) {
		t.Error("el bloque nuevo no sigue a la última regla anterior")
	}
	for _, m := range regexp.MustCompile(`([^{}]+)\{`).FindAllStringSubmatch(nuevo, -1) {
		sel := strings.TrimSpace(m[1])
		if strings.HasPrefix(sel, "@media") {
			continue
		}
		for _, s := range strings.Split(sel, ",") {
			if !strings.HasPrefix(strings.TrimSpace(s), ".mk-") {
				t.Errorf("selector fuera de mk-: %q", s)
			}
		}
	}
}

// El bloque nuevo trae sus propios puntos de corte móviles.
func TestBloqueNuevoMoviles(t *testing.T) {
	_, nuevo := bloqueNuevo(t)
	for _, mq := range []string{"@media (max-width:720px)", "@media (max-width:480px)"} {
		if !strings.Contains(nuevo, mq) {
			t.Errorf("falta %s en el bloque nuevo", mq)
		}
	}
}
