package assets

import (
	"os"
	"strings"
	"testing"
)

// bloquesMediaP73 devuelve el contenido de cada @media(max-width:480px){...} de la hoja (sin espacios).
func bloquesMediaP73(css string) []string {
	const ini = "@media(max-width:480px){"
	var out []string
	resto := css
	for {
		i := strings.Index(resto, ini)
		if i < 0 {
			return out
		}
		resto = resto[i+len(ini):]
		prof := 1
		for j := 0; j < len(resto); j++ {
			switch resto[j] {
			case '{':
				prof++
			case '}':
				prof--
			}
			if prof == 0 {
				out = append(out, resto[:j])
				resto = resto[j:]
				break
			}
		}
	}
}

// CA-5: a 480 px o menos, póster y texto de .mk-sol-detalle van en una sola columna.
func TestAceptacionP73CA5UnaColumna(t *testing.T) {
	b, err := os.ReadFile("static/solicitar.css")
	if err != nil {
		t.Fatal(err)
	}
	compacto := strings.Join(strings.Fields(string(b)), "")
	encontrado := false
	for _, bl := range bloquesMediaP73(compacto) {
		if !strings.Contains(bl, ".mk-sol-detalle") {
			continue
		}
		encontrado = true
		if !strings.Contains(bl, "flex-direction:column") && !strings.Contains(bl, "grid-template-columns:1fr") && !strings.Contains(bl, "grid-template-columns:100%") && !strings.Contains(bl, "display:block") {
			t.Errorf("la regla móvil de .mk-sol-detalle no pone una sola columna: %s", bl)
		}
	}
	if !encontrado {
		t.Error("solicitar.css no tiene @media (max-width:480px) con .mk-sol-detalle")
	}
}
