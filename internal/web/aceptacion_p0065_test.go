package web

import (
	"regexp"
	"strings"
	"testing"
)

// Pruebas de aceptación P-0065: menú de usuario en dp-nav y dp-tabbar.

// seccionP65 devuelve el HTML de la <nav> cuyo class contiene clase, hasta su </nav>.
func seccionP65(t *testing.T, cuerpo, clase string) string {
	t.Helper()
	i := strings.LastIndex(cuerpo, `class="`+clase)
	if i < 0 {
		t.Fatalf("no hay %s en la página", clase)
	}
	f := strings.Index(cuerpo[i:], "</nav>")
	if f < 0 {
		t.Fatalf("%s sin cierre", clase)
	}
	return cuerpo[i : i+f]
}

// menuP65 extrae el <details> del menú de usuario de una sección.
func menuP65(t *testing.T, seccion string) string {
	t.Helper()
	i := strings.Index(seccion, "<details")
	f := strings.Index(seccion, "</details>")
	if i < 0 || f < i {
		t.Fatalf("la sección no tiene <details>: %s", seccion)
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
		`<a href="/perfiles">Cambiar perfil</a>`,
		`<a href="/cuenta">Mi cuenta</a>`,
		`<form method="post" action="/logout">`,
		`>Salir</button>`,
		`aria-label="Menú de usuario: ` + nombrePerfilP52 + `"`,
		nombrePerfilP52,
		"3366cc",
	} {
		if !strings.Contains(c, want) {
			t.Errorf("el menú no contiene %q", want)
		}
	}
	if strings.Contains(menu, "Administración") {
		t.Error("el menú no debe contener Administración")
	}
}

// CA-1, CA-2 y CA-5: dos menús, uno en dp-nav y otro (abajo) en dp-tabbar.
func TestAceptacionP65MenuUsuario(t *testing.T) {
	e := montarP29(t)
	ck := adminP52(t, e)
	cuerpo := paginaP52(t, e, "/", ck)

	if n := len(regexp.MustCompile(`<details[^>]*mk-menu-usuario`).FindAllString(cuerpo, -1)); n != 2 {
		t.Fatalf("se esperaban 2 mk-menu-usuario, hay %d", n)
	}

	nav := seccionP65(t, cuerpo, "dp-nav")
	menuNav := menuP65(t, nav)
	if !strings.Contains(menuNav, `class="mk-menu-usuario"`) || strings.Contains(menuNav, "mk-menu-usuario-abajo") {
		t.Errorf("el menú de dp-nav debe ser mk-menu-usuario sin variante abajo: %s", menuNav)
	}
	opcionesP65(t, menuNav)
	if fuera := strings.Replace(nav, menuNav, "", 1); strings.Contains(fuera, `<a href="/perfiles"`) {
		t.Error("dp-nav conserva un enlace a /perfiles fuera del menú")
	}

	tab := seccionP65(t, cuerpo, "dp-tabbar")
	menuTab := menuP65(t, tab)
	if !strings.Contains(menuTab, "mk-menu-usuario-abajo") {
		t.Errorf("el menú de dp-tabbar necesita mk-menu-usuario-abajo: %s", menuTab)
	}
	opcionesP65(t, menuTab)

	// La barra inferior no gana elementos: máximo 5 (menú cuenta como uno).
	resto := strings.Replace(tab, menuTab, "", 1)
	elementos := 1 + strings.Count(resto, "<a ") + strings.Count(resto, "<form") + strings.Count(resto, "<details")
	if elementos > 5 {
		t.Errorf("dp-tabbar tiene %d elementos, máximo 5", elementos)
	}
}
