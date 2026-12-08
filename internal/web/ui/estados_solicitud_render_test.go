package ui

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

var claseEstadoRe = regexp.MustCompile(`class="([^"]*mk-estado[^"]*)"`)

// modificadoresRender devuelve el modificador mk-estado-* de cada etiqueta, exigiendo dp-chip y mk-estado.
func modificadoresRender(t *testing.T, out string) map[string]bool {
	t.Helper()
	mods := map[string]bool{}
	for _, m := range claseEstadoRe.FindAllStringSubmatch(out, -1) {
		clases := strings.Fields(m[1])
		if !strings.Contains(" "+m[1]+" ", " dp-chip ") || !strings.Contains(" "+m[1]+" ", " mk-estado ") {
			t.Errorf("etiqueta sin dp-chip mk-estado: %q", m[1])
		}
		for _, c := range clases {
			if strings.HasPrefix(c, "mk-estado-") {
				mods[c] = true
			}
		}
	}
	return mods
}

func TestEtiquetasEstadoSolicitudesYAdmin(t *testing.T) {
	claves := []string{"pendiente", "enviada", "disponible", "rechazada", "fallida"}
	var filas []SolicitudVista
	var abiertas []SolicitudFila
	for i, k := range claves {
		filas = append(filas, SolicitudVista{Titulo: "T" + k, Estado: estadosSolicitud[k]})
		abiertas = append(abiertas, SolicitudFila{ID: int64(i + 1), Usuario: "u", Titulo: "T" + k, Estado: k})
	}
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true})
	var a, b strings.Builder
	if err := Solicitudes("", filas).Render(ctx, &a); err != nil {
		t.Fatal(err)
	}
	if err := AdminSolicitudes("", SolicitudesVista{Abiertas: abiertas}).Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	for nombre, out := range map[string]string{"Solicitudes": a.String(), "AdminSolicitudes": b.String()} {
		if mods := modificadoresRender(t, out); len(mods) != len(claves) {
			t.Errorf("%s: %d modificadores distintos, quiero %d: %v", nombre, len(mods), len(claves), mods)
		}
	}
}
