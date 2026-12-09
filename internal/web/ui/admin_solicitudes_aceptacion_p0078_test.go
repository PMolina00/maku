package ui

import (
	"context"
	"strings"
	"testing"
)

func renderSolicitudesP0078(t *testing.T, v SolicitudesVista) string {
	t.Helper()
	var sb strings.Builder
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true})
	if err := AdminSolicitudes("", v).Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// For each failed request the reason comes before the primary button, inside the retry form.
func TestFailedReasonBeforeButton(t *testing.T) {
	v := SolicitudesVista{Abiertas: []SolicitudFila{
		{ID: 1, Usuario: "sofi", Titulo: "Peli A", Estado: "pendiente", Actualizada: "hoy"},
		{ID: 2, Usuario: "sofi", Titulo: "Peli B", Estado: "fallida", Motivo: "motivo-dos-xyz", Actualizada: "hoy"},
		{ID: 3, Usuario: "luis", Titulo: "Peli C", Estado: "fallida", Motivo: "motivo-tres-xyz", Actualizada: "hoy"},
	}}
	out := renderSolicitudesP0078(t, v)
	boton := `<button class="dp-btn primary" type="submit">Retry sending</button>`
	casos := []struct{ id, motivo string }{{"2", "motivo-dos-xyz"}, {"3", "motivo-tres-xyz"}}
	for _, c := range casos {
		form := `method="post" action="/admin/solicitudes/` + c.id + `/reintentar"`
		iForm := strings.Index(out, form)
		if iForm < 0 {
			t.Fatalf("failed %s: missing form %q", c.id, form)
		}
		iMotivo := strings.Index(out, c.motivo)
		if iMotivo < 0 {
			t.Fatalf("failed %s: missing reason", c.id)
		}
		rel := strings.Index(out[iForm:], boton)
		if rel < 0 {
			t.Fatalf("failed %s: missing button after the form", c.id)
		}
		iBoton := iForm + rel
		if iMotivo > iBoton {
			t.Errorf("failed %s: reason must come before the button", c.id)
		}
		if fin := strings.Index(out[iForm:], "</form>"); fin < 0 || fin < rel {
			t.Errorf("failed %s: button must be inside the form", c.id)
		}
	}
}

// Notice with dp-caution and the failed count; hidden when there are none.
func TestFailedNotice(t *testing.T) {
	pend := SolicitudFila{ID: 1, Usuario: "sofi", Titulo: "Peli A", Estado: "pendiente", Actualizada: "hoy"}
	v := SolicitudesVista{Abiertas: []SolicitudFila{
		pend,
		{ID: 2, Usuario: "sofi", Titulo: "Peli B", Estado: "fallida", Motivo: "m2", Actualizada: "hoy"},
		{ID: 3, Usuario: "luis", Titulo: "Peli C", Estado: "fallida", Motivo: "m3", Actualizada: "hoy"},
	}}
	out := renderSolicitudesP0078(t, v)
	aviso := "2 failed: check the reason and retry"
	if !strings.Contains(out, aviso) {
		t.Errorf("missing %q", aviso)
	}
	if !strings.Contains(out, "dp-caution") {
		t.Errorf("missing class dp-caution")
	}

	sin := renderSolicitudesP0078(t, SolicitudesVista{Abiertas: []SolicitudFila{pend}})
	if strings.Contains(sin, "failed: check the reason and retry") {
		t.Errorf("the notice must not appear without failed requests")
	}
}
