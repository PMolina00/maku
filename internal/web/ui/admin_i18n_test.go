package ui

import (
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/i18n"
)

func TestAdminUsuariosEspanol(t *testing.T) {
	f := NuevaUsuarioFila("sofi", "usuario", false, true, false, false, 2)
	ctx := i18n.ConLocale(ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true}), i18n.ES)
	var sb strings.Builder
	if err := AdminUsuarios("", []UsuarioFila{f}).Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Nuevo usuario", "Aprobación automática", "desactivada", "Conexiones"} {
		if !strings.Contains(sb.String(), want) {
			t.Errorf("missing %q in the Spanish page", want)
		}
	}
}
