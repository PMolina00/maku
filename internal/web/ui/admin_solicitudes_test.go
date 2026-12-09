package ui

import (
	"context"
	"slices"
	"strings"
	"testing"
)

func TestAdminSolicitudesRender(t *testing.T) {
	v := SolicitudesVista{
		Abiertas: []SolicitudFila{
			{ID: 1, Usuario: "sofi", Titulo: "Peli A", Estado: "pendiente", Actualizada: "hoy"},
			{ID: 2, Usuario: "sofi", Titulo: "Peli B", Estado: "fallida", Motivo: "se-rompio", Actualizada: "hoy"},
		},
		Resueltas: []SolicitudFila{{ID: 3, Usuario: "luis", Titulo: "Peli C", Estado: "enviada", Motivo: "no-se-muestra", Actualizada: "ayer"}},
	}
	var sb strings.Builder
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true})
	if err := AdminSolicitudes("", v).Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	for _, s := range []string{"sofi", "luis", "se-rompio", `name="motivo"`} {
		if !strings.Contains(out, s) {
			t.Errorf("missing %q in the render", s)
		}
	}
	// Approve and Reject only on the pending one (1), Retry only on the failed one (2), nothing on the resolved one (3).
	acciones := map[string][]string{"1": {"aprobar", "rechazar"}, "2": {"reintentar"}, "3": nil}
	for id, deben := range acciones {
		for _, a := range []string{"aprobar", "rechazar", "reintentar"} {
			form := `method="post" action="/admin/solicitudes/` + id + `/` + a + `"`
			if hay, debe := strings.Contains(out, form), slices.Contains(deben, a); hay != debe {
				t.Errorf("solicitud %s: formulario %q presente = %v, want %v", id, a, hay, debe)
			}
		}
	}
	if strings.Contains(out, "no-se-muestra") {
		t.Errorf("the reason must only show on failed requests")
	}
	if strings.Index(out, "Peli C") < strings.Index(out, "Peli B") {
		t.Errorf("resolved requests must come below open ones")
	}
}
