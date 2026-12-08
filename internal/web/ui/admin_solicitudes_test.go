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
			t.Errorf("falta %q en el render", s)
		}
	}
	// Aprobar y Rechazar solo en la pendiente (1), Reintentar solo en la fallida (2), nada en la resuelta (3).
	acciones := map[string][]string{"1": {"aprobar", "rechazar"}, "2": {"reintentar"}, "3": nil}
	for id, deben := range acciones {
		for _, a := range []string{"aprobar", "rechazar", "reintentar"} {
			form := `method="post" action="/admin/solicitudes/` + id + `/` + a + `"`
			if hay, debe := strings.Contains(out, form), slices.Contains(deben, a); hay != debe {
				t.Errorf("solicitud %s: formulario %q presente = %v, quería %v", id, a, hay, debe)
			}
		}
	}
	if strings.Contains(out, "no-se-muestra") {
		t.Errorf("el motivo solo debe verse en las fallidas")
	}
	if strings.Index(out, "Peli C") < strings.Index(out, "Peli B") {
		t.Errorf("las resueltas deben ir debajo de las abiertas")
	}
}
