package ui

import (
	"context"
	"strings"
	"testing"
)

// D7: sin color no se emite style (antes salía style="background:;"); con color, sí.
func TestPerfilesSinColorNoEmitenStyle(t *testing.T) {
	for color, quiere := range map[string]string{"": "", "#aa22cc": `style="background:#aa22cc;"`} {
		var sb strings.Builder
		ctx := ConVisitante(context.Background(), Visitante{Usuario: "ana", Perfil: "Ana", Color: color})
		v := PerfilesVista{Perfiles: []PerfilTarjeta{{ID: 1, Nombre: "Ana", Color: color}}}
		if err := Perfiles("", v).Render(ctx, &sb); err != nil {
			t.Fatal(err)
		}
		h := sb.String()
		if strings.Contains(h, "background:;") {
			t.Errorf("color %q: se emitió un style vacío", color)
		}
		for _, clase := range []string{"mk-menu-usuario-chip", "mk-perfil-btn"} {
			i := strings.Index(h, clase)
			if i < 0 {
				t.Fatalf("color %q: falta %s", color, clase)
			}
			etiqueta := h[i:]
			etiqueta = etiqueta[:strings.Index(etiqueta, ">")]
			if quiere == "" && strings.Contains(etiqueta, "style=") {
				t.Errorf("color %q: %s lleva style: %q", color, clase, etiqueta)
			}
			if quiere != "" && !strings.Contains(etiqueta, quiere) {
				t.Errorf("color %q: %s sin %s: %q", color, clase, quiere, etiqueta)
			}
		}
	}
}
