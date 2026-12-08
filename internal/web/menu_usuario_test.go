package web

import (
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/web/ui"
)

// menuEn devuelve el <details> del menú dentro de la <nav> con esa clase y el resto de la nav.
func menuEn(t *testing.T, cuerpo, clase string) (menu, resto string) {
	t.Helper()
	i := strings.LastIndex(cuerpo, `class="`+clase)
	if i < 0 {
		t.Fatalf("no hay %s", clase)
	}
	nav := cuerpo[i:]
	nav = nav[:strings.Index(nav, "</nav>")]
	a, b := strings.Index(nav, "<details"), strings.Index(nav, "</details>")
	if a < 0 || b < a {
		t.Fatalf("%s sin menú", clase)
	}
	menu = nav[a : b+len("</details>")]
	return menu, strings.Replace(nav, menu, "", 1)
}

// GET / con admin y perfil de color: un menú en dp-nav y otro (abajo) en dp-tabbar, cada uno con sus tres opciones.
func TestMenuUsuarioEnNavYTabbar(t *testing.T) {
	e := montarP29(t)
	cuerpo := paginaP52(t, e, "/", adminP52(t, e))

	if n := strings.Count(cuerpo, `<details class="mk-menu-usuario`); n != 2 {
		t.Fatalf("se esperaban 2 mk-menu-usuario, hay %d", n)
	}
	for _, c := range []struct{ clase, abajo string }{{"dp-nav", ""}, {"dp-tabbar", "mk-menu-usuario-abajo"}} {
		menu, resto := menuEn(t, cuerpo, c.clase)
		if c.abajo != "" && !strings.Contains(menu, c.abajo) {
			t.Errorf("%s: falta %s", c.clase, c.abajo)
		}
		if c.abajo == "" && strings.Contains(menu, "mk-menu-usuario-abajo") {
			t.Errorf("%s: no debe ser la variante abajo", c.clase)
		}
		m := strings.Join(strings.Fields(menu), " ")
		for _, want := range []string{
			`<a href="/perfiles">Cambiar perfil</a>`,
			`<a href="/cuenta">Mi cuenta</a>`,
			`<form method="post" action="/logout">`,
			`>Salir</button>`,
			"3366cc",
		} {
			if !strings.Contains(m, want) {
				t.Errorf("%s: el menú no contiene %q", c.clase, want)
			}
		}
		if c.abajo == "" && strings.Contains(resto, `<a href="/perfiles"`) {
			t.Error("dp-nav conserva un enlace a /perfiles fuera del menú")
		}
	}
}

// Sin perfil activo el chip muestra el nombre de usuario.
func TestMenuUsuarioSinPerfilMuestraUsuario(t *testing.T) {
	ctx := ui.ConVisitante(context.Background(), ui.Visitante{Usuario: "ana"})
	var sb strings.Builder
	if err := ui.LayoutNuevoEn("Prueba", "/x.css", "inicio").Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`aria-label="Menú de usuario: ana"`, `>ana</summary>`} {
		if !strings.Contains(sb.String(), want) {
			t.Errorf("falta %q", want)
		}
	}
}
