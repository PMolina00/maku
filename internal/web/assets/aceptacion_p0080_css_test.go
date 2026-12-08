package assets

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// CA-5: solicitar.css da a las casillas de .mk-sol-temporadas un min-height >= 44px, al final de la hoja.
func TestAceptacionP80CSSAreaDeToque(t *testing.T) {
	b, err := FS.ReadFile("static/solicitar.css")
	if err != nil {
		t.Fatal(err)
	}
	css := regexp.MustCompile(`(?s)/\*.*?\*/`).ReplaceAllString(string(b), "")
	reglas := regexp.MustCompile(`([^{}]+)\{([^{}]*)\}`).FindAllStringSubmatch(css, -1)
	alto := regexp.MustCompile(`min-height:\s*(\d+(?:\.\d+)?)px`)
	mejor, ultima := -1.0, -1
	for i, r := range reglas {
		if !strings.Contains(r[1], ".mk-sol-temporadas") {
			continue
		}
		ultima = i
		if m := alto.FindStringSubmatch(r[2]); m != nil {
			v, _ := strconv.ParseFloat(m[1], 64)
			if v > mejor {
				mejor = v
			}
		}
	}
	if mejor < 44 {
		t.Fatalf("CA-5: min-height máximo en .mk-sol-temporadas = %v px, se esperaba >= 44", mejor)
	}
	if ultima < len(reglas)-3 {
		t.Errorf("CA-5: las reglas de .mk-sol-temporadas deben ir al final de la hoja (última en %d de %d)", ultima+1, len(reglas))
	}
}
