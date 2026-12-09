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
	// Without accents or uppercase; first those starting with the query (alphabetical), then a word that starts with it, then the rest.
	if got := ids(buscarTitulos(ts, "POKEMON", "")); got != "3,6,2,1,4" {
		t.Errorf("order = %s", got)
	}
	// Several words in any order, also against the original title.
	if got := ids(buscarTitulos(ts, "zero pokemon", "")); got != "2" {
		t.Errorf("several words = %s", got)
	}
	if got := ids(buscarTitulos(ts, "kanto los", "")); got != "1" {
		t.Errorf("another order = %s", got)
	}
	if got := ids(buscarTitulos(ts, "pokemon", "animacion")); got != "6" {
		t.Errorf("genre = %s", got)
	}
	if got := buscarTitulos(ts, "", ""); len(got) != len(ts) {
		t.Errorf("without a filter it returns %d", len(got))
	}
}

func TestBuscarPaginaFragmentosYRedireccion(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, _, _, _ := sembrar(t, st)
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira (ES)", Generos: "Animación"}, true)

	// Full page: large field, chips and results; without the bar's field.
	_, c := pedir(t, srv.URL+"/buscar?q=akira", ck, "")
	for _, s := range []string{"<html", `id="q"`, `id="resultados"`, "Akira (ES)", "1 result", `aria-current`, "buscar.js"} {
		if !strings.Contains(c, s) {
			t.Errorf("/buscar without %q", s)
		}
	}
	if strings.Contains(c, `id="q-bar"`) {
		t.Error("/buscar must not carry the bar's field")
	}
	// Without a filter: browse by genre and all titles.
	_, c = pedir(t, srv.URL+"/buscar", ck, "")
	if !strings.Contains(c, "Browse by genre") || !strings.Contains(c, "Akira (ES)") || !strings.Contains(c, "autofocus") {
		t.Error("/buscar without a filter does not browse")
	}
	// Results fragment: no full document.
	_, c = pedir(t, srv.URL+"/buscar?q=akira&parcial=1", ck, "")
	if strings.Contains(c, "<html") || strings.Contains(c, "<body") || !strings.Contains(c, "Akira (ES)") || !strings.Contains(c, `data-total="1"`) {
		t.Errorf("bad fragment: %q", c)
	}
	// Other pages with a session carry the bar's field.
	_, c = pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, `id="q-bar"`) || !strings.Contains(c, `role="combobox"`) {
		t.Error("the home page does not carry the bar's field")
	}
	// Old links redirect to /buscar.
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
	// Without a session: login.
	req, _ := http.NewRequest("GET", srv.URL+"/buscar?q=x&parcial=1", nil)
	r, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode/100 != 3 || r.Header.Get("Location") != "/login" {
		t.Errorf("without a session: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestBuscarEnlaceSolicitar(t *testing.T) {
	srv, ck, _, _ := entornoFile(t)
	_, c := pedir(t, srv.URL+"/buscar?q=a+b%26c", ck, "")
	if !strings.Contains(c, `href="/solicitar?q=a+b%26c"`) {
		t.Errorf("without a link to solicitar with escaped q: %q", c)
	}
	if !strings.Contains(c, "Not here? Request it") {
		t.Error("no link text")
	}
	_, c = pedir(t, srv.URL+"/buscar", ck, "")
	// The navigation bar links /solicitar on every page: here only the Search link.
	if strings.Contains(c, "/solicitar?q=") {
		t.Error("without search text there must be no link")
	}
}

func TestBuscarSinPermisoNoHayEnlaceSolicitar(t *testing.T) {
	var b strings.Builder
	ctx := ui.ConVisitante(context.Background(), ui.Visitante{Solicitar: false})
	if err := ui.ResultadosBuscar(ui.BuscarVista{Q: "algo"}).Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(b.String(), "Not here? Request it") || strings.Contains(b.String(), "/solicitar?q=") {
		t.Errorf("without permission there must be no link: %q", b.String())
	}
	b.Reset()
	ctx = ui.ConVisitante(context.Background(), ui.Visitante{Solicitar: true})
	if err := ui.ResultadosBuscar(ui.BuscarVista{Q: "a&b c"}).Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.String(), `href="/solicitar?q=a%26b+c"`) {
		t.Errorf("unescaped link: %q", b.String())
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
		t.Errorf("suggestions = %d, want 8", n)
	}
	if strings.Contains(c, "<html") || !strings.Contains(c, "See all results") || !strings.Contains(c, `href="/buscar?q=peli"`) {
		t.Errorf("bad fragment: %q", c)
	}
	// A long q is trimmed without breaking.
	if r, _ := pedir(t, srv.URL+"/buscar?q="+strings.Repeat("a", 500), ck, ""); r.StatusCode != 200 {
		t.Errorf("long q: %d", r.StatusCode)
	}
}
