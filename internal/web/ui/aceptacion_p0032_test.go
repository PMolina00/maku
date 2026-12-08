package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// CA-4: "Administración" aparece en las dos barras solo si Administrar es true.
func TestAceptacionP32CA4EnlaceAdministracion(t *testing.T) {
	paginas := map[string]templ.Component{
		"LayoutNuevo":   LayoutNuevo("Inicio", "/c.css", true),
		"LayoutNuevoEn": LayoutNuevoEn("Inicio", "/c.css", "inicio"),
	}
	for nombre, p := range paginas {
		t.Run(nombre, func(t *testing.T) {
			render := func(v Visitante) string {
				var sb strings.Builder
				if err := p.Render(ConVisitante(context.Background(), v), &sb); err != nil {
					t.Fatal(err)
				}
				return sb.String()
			}
			if n := strings.Count(render(Visitante{Usuario: "admin", Administrar: true}), "Administración"); n < 2 {
				t.Errorf("con Administrar=true aparece %d veces, se esperaban al menos 2 (superior e inferior)", n)
			}
			if n := strings.Count(render(Visitante{Usuario: "luis"}), "Administración"); n != 0 {
				t.Errorf("con Administrar=false aparece %d veces", n)
			}
		})
	}
}
