package ui

import (
	"context"
	"strings"
	"testing"
)

func TestFallidasAbiertasYAviso(t *testing.T) {
	filas := []SolicitudFila{
		{ID: 1, Estado: "pendiente"},
		{ID: 2, Estado: "fallida", Motivo: "m"},
	}
	if n := fallidasAbiertas(filas); n != 1 {
		t.Fatalf("fallidasAbiertas = %d, quiero 1", n)
	}
	var sb strings.Builder
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true})
	if err := AdminSolicitudes("", SolicitudesVista{Abiertas: filas}).Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "1 fallidas: revisá el motivo y reintentá") {
		t.Errorf("falta el aviso con N=1")
	}
}
