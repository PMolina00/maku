package web

import (
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/web/ui"
)

// menuEn returns the menu <details> inside the <nav> with that class and the rest of the nav.
func menuEn(t *testing.T, cuerpo, clase string) (menu, resto string) {
	t.Helper()
	i := strings.LastIndex(cuerpo, `class="`+clase)
	if i < 0 {
		t.Fatalf("no %s", clase)
	}
	nav := cuerpo[i:]
	nav = nav[:strings.Index(nav, "</nav>")]
	a, b := strings.Index(nav, "<details"), strings.Index(nav, "</details>")
	if a < 0 || b < a {
		t.Fatalf("%s without menu", clase)
	}
	menu = nav[a : b+len("</details>")]
	return menu, strings.Replace(nav, menu, "", 1)
}

// GET / with admin and a colored profile: one menu in dp-nav and another (bottom) in dp-tabbar, each with its three options.
func TestMenuUsuarioEnNavYTabbar(t *testing.T) {
	e := montarP29(t)
	cuerpo := paginaP52(t, e, "/", adminP52(t, e))

	if n := strings.Count(cuerpo, `<details class="mk-menu-usuario`); n != 2 {
		t.Fatalf("want 2 mk-menu-usuario, got %d", n)
	}
	for _, c := range []struct{ clase, abajo string }{{"dp-nav", ""}, {"dp-tabbar", "mk-menu-usuario-abajo"}} {
		menu, resto := menuEn(t, cuerpo, c.clase)
		if c.abajo != "" && !strings.Contains(menu, c.abajo) {
			t.Errorf("%s: missing %s", c.clase, c.abajo)
		}
		if c.abajo == "" && strings.Contains(menu, "mk-menu-usuario-abajo") {
			t.Errorf("%s: must not be the bottom variant", c.clase)
		}
		m := strings.Join(strings.Fields(menu), " ")
		for _, want := range []string{
			`<a href="/perfiles">Switch profile</a>`,
			`<a href="/cuenta">My account</a>`,
			`<form method="post" action="/logout">`,
			`>Sign out</button>`,
			"3366cc",
		} {
			if !strings.Contains(m, want) {
				t.Errorf("%s: menu does not contain %q", c.clase, want)
			}
		}
		if c.abajo == "" && strings.Contains(resto, `<a href="/perfiles"`) {
			t.Error("dp-nav keeps a link to /perfiles outside the menu")
		}
	}
}

// Without an active profile the chip shows the username.
func TestMenuUsuarioSinPerfilMuestraUsuario(t *testing.T) {
	ctx := ui.ConVisitante(context.Background(), ui.Visitante{Usuario: "ana"})
	var sb strings.Builder
	if err := ui.LayoutNuevoEn("Prueba", "/x.css", "inicio").Render(ctx, &sb); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`aria-label="User menu: ana"`, `>ana</summary>`} {
		if !strings.Contains(sb.String(), want) {
			t.Errorf("missing %q", want)
		}
	}
}
