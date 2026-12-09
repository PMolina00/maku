package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"
)

// The admin link appears in both bars only if Administrar is true.
func TestAdminLinkInBothBars(t *testing.T) {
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
			if n := strings.Count(render(Visitante{Usuario: "admin", Administrar: true}), "Admin"); n < 2 {
				t.Errorf("with Administrar=true it appears %d times, expected at least 2 (top and bottom)", n)
			}
			if n := strings.Count(render(Visitante{Usuario: "luis"}), "Admin"); n != 0 {
				t.Errorf("with Administrar=false it appears %d times", n)
			}
		})
	}
}
