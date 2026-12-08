package assets

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// CA-3 (P-0065): estilos del menú de usuario al final de maku.css.
func TestAceptacionP65CA3EstilosMenuUsuario(t *testing.T) {
	css := leerCSS(t)
	i := strings.Index(css, ".mk-menu-usuario")
	if i < 0 {
		t.Fatal("faltan los estilos .mk-menu-usuario")
	}
	bloque := strings.Join(strings.Fields(css[i:]), "")

	for _, c := range []string{".mk-menu-usuario-chip", ".mk-menu-usuario-panel", ".mk-menu-usuario-abajo"} {
		if !strings.Contains(bloque, c) {
			t.Errorf("falta el selector %s", c)
		}
	}

	// El panel de la variante inferior se abre hacia arriba.
	abajo := regexp.MustCompile(`\.mk-menu-usuario-abajo[^{}]*\{[^}]*bottom:`)
	if !abajo.MatchString(bloque) {
		t.Error("falta la regla que abre hacia arriba el panel de .mk-menu-usuario-abajo")
	}

	// :focus-visible para el chip y para las opciones.
	if !regexp.MustCompile(`\.mk-menu-usuario-chip:focus-visible`).MatchString(bloque) {
		t.Error("falta :focus-visible para el chip")
	}
	opciones := regexp.MustCompile(`\.mk-menu-usuario-panel[^{}]*:focus-visible[^{}]*\{[^}]*(outline|box-shadow)`)
	if !opciones.MatchString(bloque) {
		t.Error("falta :focus-visible con indicador para las opciones del panel")
	}

	// Opciones de al menos 44px de alto.
	ok := false
	for _, m := range regexp.MustCompile(`min-height:(\d+(?:\.\d+)?)(px|rem)`).FindAllStringSubmatch(bloque, -1) {
		v, _ := strconv.ParseFloat(m[1], 64)
		if m[2] == "rem" {
			v *= 16
		}
		if v >= 44 {
			ok = true
		}
	}
	if !ok {
		t.Error("las opciones necesitan min-height de al menos 44px")
	}

	if !strings.Contains(bloque, "@media(max-width:480px)") {
		t.Error("falta @media (max-width:480px)")
	}

	// Solo selectores .mk- en el bloque nuevo (fuera de at-rules).
	for _, m := range regexp.MustCompile(`(?:^|[}])([^{}@]+)\{`).FindAllStringSubmatch(bloque, -1) {
		for _, sel := range strings.Split(m[1], ",") {
			if !strings.HasPrefix(sel, ".mk-") {
				t.Errorf("selector que no empieza por .mk-: %q", sel)
			}
		}
	}
}
