package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/ui"
)

func TestBuscarTitulosAcentosPalabrasYOrden(t *testing.T) {
	ts := []store.TituloLista{
		{ID: 1, Nombre: "Los Pokémon de Kanto"},
		{ID: 2, Nombre: "Zeta", Original: "Pokemon Zero"},
		{ID: 3, Nombre: "Pokémon"},
		{ID: 4, Nombre: "Mundo de Pokemón"},
		{ID: 5, Nombre: "Otra cosa"},
		{ID: 6, Nombre: "Pokémon Azul", Generos: "Animación"},
	}
	ids := func(r []store.TituloLista) string {
		var s []string
		for _, t := range r {
			s = append(s, fmt.Sprint(t.ID))
		}
		return strings.Join(s, ",")
	}
	// Sin acentos ni mayúsculas; primero los que empiezan por la consulta (alfabético), luego palabra que empieza, luego el resto.
	if got := ids(buscarTitulos(ts, "POKEMON", "")); got != "3,6,2,1,4" {
		t.Errorf("orden = %s", got)
	}
	// Varias palabras en cualquier orden, también contra el título original.
	if got := ids(buscarTitulos(ts, "zero pokemon", "")); got != "2" {
		t.Errorf("varias palabras = %s", got)
	}
	if got := ids(buscarTitulos(ts, "kanto los", "")); got != "1" {
		t.Errorf("otro orden = %s", got)
	}
	if got := ids(buscarTitulos(ts, "pokemon", "animacion")); got != "6" {
		t.Errorf("género = %s", got)
	}
	if got := buscarTitulos(ts, "", ""); len(got) != len(ts) {
		t.Errorf("sin filtro devuelve %d", len(got))
	}
}

func TestBuscarPaginaFragmentosYRedireccion(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, _, _, _ := sembrar(t, st)
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira (ES)", Generos: "Animación"}, true)

	// Página completa: campo grande, chips y resultados; sin el campo de la barra.
	_, c := pedir(t, srv.URL+"/buscar?q=akira", ck, "")
	for _, s := range []string{"<html", `id="q"`, `id="resultados"`, "Akira (ES)", "1 resultado", `aria-current`, "buscar.js"} {
		if !strings.Contains(c, s) {
			t.Errorf("/buscar sin %q", s)
		}
	}
	if strings.Contains(c, `id="q-bar"`) {
		t.Error("/buscar no debe llevar el campo de la barra")
	}
	// Sin filtro: explorar por género y todos los títulos.
	_, c = pedir(t, srv.URL+"/buscar", ck, "")
	if !strings.Contains(c, "Explorar por género") || !strings.Contains(c, "Akira (ES)") || !strings.Contains(c, "autofocus") {
		t.Error("/buscar sin filtro no explora")
	}
	// Fragmento de resultados: sin documento completo.
	_, c = pedir(t, srv.URL+"/buscar?q=akira&parcial=1", ck, "")
	if strings.Contains(c, "<html") || strings.Contains(c, "<body") || !strings.Contains(c, "Akira (ES)") || !strings.Contains(c, `data-total="1"`) {
		t.Errorf("parcial mal: %q", c)
	}
	// Otras páginas con sesión llevan el campo de la barra.
	_, c = pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, `id="q-bar"`) || !strings.Contains(c, `role="combobox"`) {
		t.Error("la portada no lleva el campo de la barra")
	}
	// Enlaces viejos redirigen a /buscar.
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for ruta, dest := range map[string]string{"/?q=x": "/buscar?q=x", "/?genero=Drama": "/buscar?genero=Drama"} {
		req, _ := http.NewRequest("GET", srv.URL+ruta, nil)
		req.AddCookie(ck)
		r, err := cl.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode/100 != 3 || r.Header.Get("Location") != dest {
			t.Errorf("%s -> %d %q", ruta, r.StatusCode, r.Header.Get("Location"))
		}
	}
	// Sin sesión: login.
	req, _ := http.NewRequest("GET", srv.URL+"/buscar?q=x&parcial=1", nil)
	r, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode/100 != 3 || r.Header.Get("Location") != "/login" {
		t.Errorf("sin sesión: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestBuscarEnlaceSolicitar(t *testing.T) {
	srv, ck, _, _ := entornoFile(t)
	_, c := pedir(t, srv.URL+"/buscar?q=a+b%26c", ck, "")
	if !strings.Contains(c, `href="/solicitar?q=a+b%26c"`) {
		t.Errorf("sin enlace a solicitar con q escapado: %q", c)
	}
	if !strings.Contains(c, "¿No está? Solicitalo") {
		t.Error("sin texto del enlace")
	}
	_, c = pedir(t, srv.URL+"/buscar", ck, "")
	// La barra de navegación (N-01) enlaza /solicitar en todas las páginas: aquí solo el enlace de Buscar.
	if strings.Contains(c, "/solicitar?q=") {
		t.Error("sin texto de búsqueda no debe haber enlace")
	}
}

func TestBuscarSinPermisoNoHayEnlaceSolicitar(t *testing.T) {
	var b strings.Builder
	ctx := ui.ConVisitante(context.Background(), ui.Visitante{Solicitar: false})
	if err := ui.ResultadosBuscar(ui.BuscarVista{Q: "algo"}).Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "¿No está? Solicitalo") || strings.Contains(b.String(), "/solicitar?q=") {
		t.Errorf("sin permiso no debe haber enlace: %q", b.String())
	}
	b.Reset()
	ctx = ui.ConVisitante(context.Background(), ui.Visitante{Solicitar: true})
	if err := ui.ResultadosBuscar(ui.BuscarVista{Q: "a&b c"}).Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `href="/solicitar?q=a%26b+c"`) {
		t.Errorf("enlace sin escapar: %q", b.String())
	}
}

func TestBuscarSugerenciasMaximo8(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/r"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 12; i++ {
		if _, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: fmt.Sprintf("Peli %02d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	_, c := pedir(t, srv.URL+"/buscar?q=peli&sugerir=1", ck, "")
	if n := strings.Count(c, `class="mk-sug-item"`); n != 8 {
		t.Errorf("sugerencias = %d, quiero 8", n)
	}
	if strings.Contains(c, "<html") || !strings.Contains(c, "Ver todos los resultados") || !strings.Contains(c, `href="/buscar?q=peli"`) {
		t.Errorf("fragmento mal: %q", c)
	}
	// q largo se recorta sin romper.
	if r, _ := pedir(t, srv.URL+"/buscar?q="+strings.Repeat("a", 500), ck, ""); r.StatusCode != 200 {
		t.Errorf("q largo: %d", r.StatusCode)
	}
}
