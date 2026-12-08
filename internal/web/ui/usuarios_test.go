package ui

import (
	"context"
	"regexp"
	"strings"
	"testing"
)

func TestAdminUsuariosEnlaces(t *testing.T) {
	a := NuevaUsuarioFila("admin", "admin", true, true, true, true, 1)
	a.ID = 7
	s := NuevaUsuarioFila("sofi", "usuario", false, true, false, true, 0)
	s.ID = 12
	var sb strings.Builder
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true})
	if err := AdminUsuarios("", []UsuarioFila{a, s}).Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	for _, href := range []string{`href="/admin/usuarios/7"`, `href="/admin/usuarios/12"`} {
		if !strings.Contains(sb.String(), href) {
			t.Errorf("falta %s", href)
		}
	}
}

func TestAdminUsuariosRender(t *testing.T) {
	filas := []UsuarioFila{
		NuevaUsuarioFila("admin", "admin", true, true, true, true, 1),
		NuevaUsuarioFila("sofi", "usuario", false, true, false, false, 2),
	}
	var sb strings.Builder
	ctx := ConVisitante(context.Background(), Visitante{Usuario: "admin", Administrar: true})
	if err := AdminUsuarios("", filas).Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	out := sb.String()

	cuerpo := out[strings.Index(out, "<tbody>"):]
	partes := strings.Split(cuerpo, "<tr>")[1:]
	if len(partes) != 2 {
		t.Fatalf("filas: %d, quería 2", len(partes))
	}
	casos := []struct {
		fila     string
		quiero   []string
		marcadas int
	}{
		{partes[0], []string{">admin<", ">activa<", ">1<"}, 3},
		{partes[1], []string{">sofi<", ">usuario<", ">desactivada<", ">2<"}, 1},
	}
	for _, c := range casos {
		for _, s := range c.quiero {
			if !strings.Contains(c.fila, s) {
				t.Errorf("falta %q en la fila %q", s, c.fila)
			}
		}
		if n := strings.Count(c.fila, "checked"); n != c.marcadas {
			t.Errorf("casillas marcadas: %d, quería %d", n, c.marcadas)
		}
	}

	if regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`).MatchString(out) {
		t.Errorf("el HTML contiene caracteres japoneses")
	}
	if regexp.MustCompile(`\bPIN\b`).MatchString(out) || strings.Contains(out, "Infantil") {
		t.Errorf("el HTML contiene \"PIN\" o \"Infantil\"")
	}
	var base strings.Builder
	if err := AdminSolicitudes("", SolicitudesVista{}).Render(ctx, &base); err != nil {
		t.Fatal(err)
	}
	for _, e := range []string{"<style", "<link"} {
		if strings.Count(out, e) > strings.Count(base.String(), e) {
			t.Errorf("etiquetas %s nuevas", e)
		}
	}
}
