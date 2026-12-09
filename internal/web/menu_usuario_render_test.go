package web

import (
	"regexp"
	"strings"
	"testing"
)

// Acceptance tests: user menu in dp-nav and dp-tabbar.

// seccionP65 returns the HTML of the <nav> whose class contains clase, up to its </nav>.
func seccionP65(t *testing.T, cuerpo, clase string) string {
	t.Helper()
	i := strings.LastIndex(cuerpo, `class="`+clase)
	if i < 0 {
		t.Fatalf("no %s on the page", clase)
	}
	f := strings.Index(cuerpo[i:], "</nav>")
	if f < 0 {
		t.Fatalf("%s not closed", clase)
	}
	return cuerpo[i : i+f]
}

// menuP65 extracts the user menu <details> from a section.
func menuP65(t *testing.T, seccion string) string {
	t.Helper()
	i := strings.Index(seccion, "<details")
	f := strings.Index(seccion, "</details>")
	if i < 0 || f < i {
		t.Fatalf("the section has no <details>: %s", seccion)
	}
	return seccion[i : f+len("</details>")]
}

func compactoP65(s string) string { return strings.Join(strings.Fields(s), " ") }

func opcionesP65(t *testing.T, menu string) {
	t.Helper()
	c := compactoP65(menu)
	for _, want := range []string{
		`class="mk-menu-usuario-chip"`,
		`class="mk-menu-usuario-panel"`,
		`<a href="/perfiles">Switch profile</a>`,
		`<a href="/cuenta">My account</a>`,
		`<form method="post" action="/logout">`,
		`>Sign out</button>`,
		`aria-label="User menu: ` + nombrePerfilP52 + `"`,
		nombrePerfilP52,
		"3366cc",
	} {
		if !strings.Contains(c, want) {
			t.Errorf("the menu does not contain %q", want)
		}
	}
	if strings.Contains(menu, "Admin") {
		t.Error("the menu must not contain Administration")
	}
}

// Two menus, one in dp-nav and one (bottom) in dp-tabbar.
func TestAceptacionMenuUsuario(t *testing.T) {
	e := montarP29(t)
	ck := adminP52(t, e)
	cuerpo := paginaP52(t, e, "/", ck)

	if n := len(regexp.MustCompile(`<details[^>]*mk-menu-usuario`).FindAllString(cuerpo, -1)); n != 2 {
		t.Fatalf("want 2 mk-menu-usuario, got %d", n)
	}

	nav := seccionP65(t, cuerpo, "dp-nav")
	menuNav := menuP65(t, nav)
	if !strings.Contains(menuNav, `class="mk-menu-usuario"`) || strings.Contains(menuNav, "mk-menu-usuario-abajo") {
		t.Errorf("the dp-nav menu must be mk-menu-usuario without the bottom variant: %s", menuNav)
	}
	opcionesP65(t, menuNav)
	if fuera := strings.Replace(nav, menuNav, "", 1); strings.Contains(fuera, `<a href="/perfiles"`) {
		t.Error("dp-nav keeps a link to /perfiles outside the menu")
	}

	tab := seccionP65(t, cuerpo, "dp-tabbar")
	menuTab := menuP65(t, tab)
	if !strings.Contains(menuTab, "mk-menu-usuario-abajo") {
		t.Errorf("the dp-tabbar menu needs mk-menu-usuario-abajo: %s", menuTab)
	}
	opcionesP65(t, menuTab)

	// The bottom bar gains no elements: at most 5 (the account menu counts as one).
	resto := strings.Replace(tab, menuTab, "", 1)
	elementos := 1 + strings.Count(resto, "<a ") + strings.Count(resto, "<form") + strings.Count(resto, "<details")
	if elementos > 5 {
		t.Errorf("dp-tabbar has %d elements, max 5", elementos)
	}
}
