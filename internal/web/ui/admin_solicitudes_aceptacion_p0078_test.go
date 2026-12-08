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

// CA-1: en cada fallida el motivo va antes del botón primario, dentro del formulario de reintento.
func TestP0078CA1MotivoAntesDelBoton(t *testing.T) {
	v := SolicitudesVista{Abiertas: []SolicitudFila{
		{ID: 1, Usuario: "sofi", Titulo: "Peli A", Estado: "pendiente", Actualizada: "hoy"},
		{ID: 2, Usuario: "sofi", Titulo: "Peli B", Estado: "fallida", Motivo: "motivo-dos-xyz", Actualizada: "hoy"},
		{ID: 3, Usuario: "luis", Titulo: "Peli C", Estado: "fallida", Motivo: "motivo-tres-xyz", Actualizada: "hoy"},
	}}
	out := renderSolicitudesP0078(t, v)
	boton := `<button class="dp-btn primary" type="submit">Reintentar envío</button>`
	casos := []struct{ id, motivo string }{{"2", "motivo-dos-xyz"}, {"3", "motivo-tres-xyz"}}
	for _, c := range casos {
		form := `method="post" action="/admin/solicitudes/` + c.id + `/reintentar"`
		iForm := strings.Index(out, form)
		if iForm < 0 {
			t.Fatalf("fallida %s: falta el formulario %q", c.id, form)
		}
		iMotivo := strings.Index(out, c.motivo)
		if iMotivo < 0 {
			t.Fatalf("fallida %s: falta el motivo", c.id)
		}
		rel := strings.Index(out[iForm:], boton)
		if rel < 0 {
			t.Fatalf("fallida %s: falta el botón tras el formulario", c.id)
		}
		iBoton := iForm + rel
		if iMotivo > iBoton {
			t.Errorf("fallida %s: el motivo debe ir antes del botón", c.id)
		}
		if fin := strings.Index(out[iForm:], "</form>"); fin < 0 || fin < rel {
			t.Errorf("fallida %s: el botón debe estar dentro del formulario", c.id)
		}
	}
}

// CA-2: aviso con dp-caution y número de fallidas; oculto sin fallidas.
func TestP0078CA2AvisoDeFallidas(t *testing.T) {
	pend := SolicitudFila{ID: 1, Usuario: "sofi", Titulo: "Peli A", Estado: "pendiente", Actualizada: "hoy"}
	v := SolicitudesVista{Abiertas: []SolicitudFila{
		pend,
		{ID: 2, Usuario: "sofi", Titulo: "Peli B", Estado: "fallida", Motivo: "m2", Actualizada: "hoy"},
		{ID: 3, Usuario: "luis", Titulo: "Peli C", Estado: "fallida", Motivo: "m3", Actualizada: "hoy"},
	}}
	out := renderSolicitudesP0078(t, v)
	aviso := "2 fallidas: revisá el motivo y reintentá"
	if !strings.Contains(out, aviso) {
		t.Errorf("falta %q", aviso)
	}
	if !strings.Contains(out, "dp-caution") {
		t.Errorf("falta la clase dp-caution")
	}

	sin := renderSolicitudesP0078(t, SolicitudesVista{Abiertas: []SolicitudFila{pend}})
	if strings.Contains(sin, "fallidas: revisá el motivo y reintentá") {
		t.Errorf("sin fallidas no debe aparecer el aviso")
	}
}
