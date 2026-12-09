package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	tmdbSerieP80 = 1399
	tmdbPeliP80  = 603
)

type entornoP80 struct {
	srv        *httptest.Server
	st         *store.Store
	sofi, pepe *http.Client // sofi can request; pepe cannot
	sofiID     int64
}

// montarP80 starts the router with a fake TMDB (series with seasons 0 to 3) and Sonarr configured or not.
func montarP80(t *testing.T, sonarr bool) *entornoP80 {
	t.Helper()
	e := &entornoP80{}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "p80.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	e.st = st

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/3/tv/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": tmdbSerieP80, "name": "Serie Falsa", "original_name": "Serie Falsa",
				"overview": "x", "first_air_date": "2011-04-17",
				"seasons": []map[string]any{
					{"season_number": 0, "name": "Especiales", "episode_count": 2},
					{"season_number": 1, "name": "Temporada 1", "episode_count": 10},
					{"season_number": 2, "name": "Temporada 2", "episode_count": 8},
					{"season_number": 3, "name": "Temporada 3", "episode_count": 6},
				}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": tmdbPeliP80, "title": "Matrix Nueva", "original_title": "Matrix Nueva", "overview": "x", "release_date": "1999-03-30"})
	}))
	t.Cleanup(tmdb.Close)

	cli := &meta.Cliente{Base: tmdb.URL, BaseImg: tmdb.URL, Clave: "K", Idioma: "es-MX", HTTP: tmdb.Client()}
	var svc *solicitud.Servicio
	if sonarr {
		svc = solicitud.Nuevo(st, cli, arr.NuevoRadarr("http://127.0.0.1:1", "k", "", ""), arr.NuevoSonarr("http://127.0.0.1:1", "k", "", ""))
	} else {
		svc = solicitud.Nuevo(st, cli, arr.NuevoRadarr("http://127.0.0.1:1", "k", "", ""), nil)
	}

	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	if e.sofiID, err = st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = st.CrearCuenta(store.Cuenta{Usuario: "pepe", Hash: string(h), Rol: "usuario", Solicitar: false, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, TMDB: cli, Solicitudes: svc,
	}))
	t.Cleanup(e.srv.Close)
	z := &entornoZ01a{srv: e.srv}
	entrar := func(u string) *http.Client {
		c := clienteZ01a(t)
		if est, loc, _ := z.postZ01a(t, c, "/login", url.Values{"usuario": {u}, "clave": {"secreto"}}); est != http.StatusSeeOther {
			t.Fatalf("login of %s: %d -> %q", u, est, loc)
		}
		return c
	}
	e.sofi, e.pepe = entrar("sofi"), entrar("pepe")
	return e
}

// enBiblioteca registers the series with one episode with a file in each given season.
func (e *entornoP80) enBiblioteca(t *testing.T, temporadas ...int64) {
	t.Helper()
	lib, err := e.st.InsertarLibrary(store.Library{Kind: "show", Root: "/p80"})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := e.st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie Falsa", Year: 2011})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.GuardarMeta(store.Meta{TitleID: tit, TmdbID: tmdbSerieP80, Titulo: "Serie Falsa"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, n := range temporadas {
		se, err := e.st.InsertarSeason(store.Season{TitleID: tit, Number: n})
		if err != nil {
			t.Fatal(err)
		}
		ep, err := e.st.InsertarEpisode(store.Episode{SeasonID: se, Number: 1, Name: "x"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.st.InsertarFile(store.File{EpisodeID: ep, Path: "/p80/s" + string(rune('0'+n)) + ".mkv", Size: 1}); err != nil {
			t.Fatal(err)
		}
	}
}

// solicitada creates an active request; without seasons it covers the whole series.
func (e *entornoP80) solicitada(t *testing.T, estado string, temporadas ...int) {
	t.Helper()
	x := store.Solicitud{CuentaID: e.sofiID, Kind: "show", TMDBID: tmdbSerieP80, Titulo: "Serie Falsa", Anio: 2011, Estado: estado, Temporadas: temporadas}
	if _, err := e.st.CrearSolicitud(x); err != nil {
		t.Fatal(err)
	}
}

func (e *entornoP80) pagina(t *testing.T, cli *http.Client, ruta string) string {
	t.Helper()
	est, _, cuerpo := (&entornoZ01a{srv: e.srv}).getZ01a(t, cli, ruta)
	if est != http.StatusOK {
		t.Fatalf("GET %s: %d, want 200", ruta, est)
	}
	return cuerpo
}

// casillaP80 returns the <input> tag of season n's checkbox, or "" if it does not exist.
func casillaP80(html string, n string) string {
	re := regexp.MustCompile(`<input[^>]*name="temporada"[^>]*>`)
	for _, m := range re.FindAllString(html, -1) {
		if strings.Contains(m, `value="`+n+`"`) {
			return m
		}
	}
	return ""
}

// Full form with one checkbox per season on the title page.
func TestAceptacionTemporadasFormulario(t *testing.T) {
	e := montarP80(t, true)
	html := e.pagina(t, e.sofi, "/solicitar/show/1399")
	for _, s := range []string{
		`<form method="post" action="/solicitar" class="mk-sol-temporadas">`,
		`name="kind" value="show"`, `name="tmdb_id" value="1399"`,
		`<fieldset>`, `<legend>Seasons</legend>`, `Request seasons`,
		`Specials`, `Season 1`, `Season 2`, `Season 3`,
		`2 episodes`, `10 episodes`, `8 episodes`, `6 episodes`,
	} {
		if !strings.Contains(html, s) {
			t.Errorf("missing %q", s)
		}
	}
	for _, n := range []string{"0", "1", "2", "3"} {
		c := casillaP80(html, n)
		if c == "" || !strings.Contains(c, `type="checkbox"`) {
			t.Errorf("missing checkbox for season %s (%q)", n, c)
		}
	}
	if strings.Count(html, "<label") < 4 {
		t.Error("want one <label> per season")
	}
}

// By default only season 1; if it is covered, none.
func TestAceptacionMarcadoPorDefecto(t *testing.T) {
	casos := []struct {
		nombre string
		prep   func(e *entornoP80)
		marcan []string
	}{
		{"sin cobertura", func(*entornoP80) {}, []string{"1"}},
		{"temporada 1 cubierta", func(e *entornoP80) { e.solicitada(t, "pendiente", 1) }, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := montarP80(t, true)
			c.prep(e)
			html := e.pagina(t, e.sofi, "/solicitar/show/1399")
			var got []string
			for _, n := range []string{"0", "1", "2", "3"} {
				cas := casillaP80(html, n)
				if cas == "" {
					t.Fatalf("missing checkbox %s", n)
				}
				if strings.Contains(cas, "checked") {
					got = append(got, n)
				}
			}
			if strings.Join(got, ",") != strings.Join(c.marcan, ",") {
				t.Errorf("checked %v, want %v", got, c.marcan)
			}
		})
	}
}

// Mixed coverage, everything covered and whole series.
func TestAceptacionCobertura(t *testing.T) {
	e := montarP80(t, true)
	e.enBiblioteca(t, 1)
	e.solicitada(t, "pendiente", 2)
	html := e.pagina(t, e.sofi, "/solicitar/show/1399")
	for _, n := range []string{"1", "2"} {
		c := casillaP80(html, n)
		if !strings.Contains(c, "disabled") || strings.Contains(c, "checked") {
			t.Errorf("season %s should be disabled and unchecked: %q", n, c)
		}
	}
	for _, n := range []string{"0", "3"} {
		if c := casillaP80(html, n); c == "" || strings.Contains(c, "disabled") {
			t.Errorf("season %s should be enabled: %q", n, c)
		}
	}
	for _, s := range []string{"In library", "Requested: Pending"} {
		if !strings.Contains(html, s) {
			t.Errorf("missing %q", s)
		}
	}
	if !strings.Contains(html, "mk-sol-temporadas") {
		t.Error("with free seasons the form must remain")
	}

	// With everything covered: the list remains, disabled and with its status; neutral notice and no button.
	const aviso = "No seasons left to request."
	todas := montarP80(t, true)
	todas.enBiblioteca(t, 0, 1, 2)
	todas.solicitada(t, "pendiente", 3)
	entera := montarP80(t, true)
	entera.solicitada(t, "pendiente")
	biblio := montarP80(t, true)
	biblio.enBiblioteca(t, 0, 1, 2, 3)
	casos := map[string]struct {
		env     *entornoP80
		estados []string
	}{
		"todas cubiertas":     {todas, []string{"In library", "Requested: Pending"}},
		"serie entera":        {entera, []string{"Requested: Pending"}},
		"todas en biblioteca": {biblio, []string{"In library"}},
	}
	for nombre, c := range casos {
		h := c.env.pagina(t, c.env.sofi, "/solicitar/show/1399")
		if !strings.Contains(h, aviso) || strings.Contains(h, "Ya pediste") {
			t.Errorf("(%s): expected the notice %q", nombre, aviso)
		}
		if strings.Contains(h, `<form method="post" action="/solicitar"`) || strings.Contains(h, "Request seasons") {
			t.Errorf("(%s): there should be no form or button", nombre)
		}
		for _, n := range []string{"0", "1", "2", "3"} {
			if c := casillaP80(h, n); c == "" || !strings.Contains(c, "disabled") || strings.Contains(c, "checked") {
				t.Errorf("(%s): season %s should be listed disabled: %q", nombre, n, c)
			}
		}
		for _, s := range c.estados {
			if !strings.Contains(h, s) {
				t.Errorf("(%s): missing state %q", nombre, s)
			}
		}
	}
}

// Without permission, without Sonarr and movies.
func TestAceptacionSinFormulario(t *testing.T) {
	e := montarP80(t, true)
	h := e.pagina(t, e.pepe, "/solicitar/show/1399")
	if !strings.Contains(h, "Season 1") || strings.Contains(h, `name="temporada"`) || strings.Contains(h, "mk-sol-temporadas") {
		t.Error("without permission it must list seasons without checkboxes or form")
	}
	// /solicitar requires the permission, so without it "Back to Request" is not offered (it would give 403).
	if strings.Contains(h, "Back to Request") || strings.Contains(h, `href="/solicitar"`) {
		t.Error("without permission it must not link to /solicitar")
	}
	if h := e.pagina(t, e.sofi, "/solicitar/show/1399"); !strings.Contains(h, "Back to Request") {
		t.Error("with permission the Back to Request link must remain")
	}
	if h := e.pagina(t, e.sofi, "/solicitar/movie/603"); strings.Contains(h, "mk-sol-temporadas") || strings.Contains(h, `name="temporada"`) {
		t.Error("the movie must not carry the seasons form")
	}
	sin := montarP80(t, false)
	h = sin.pagina(t, sin.sofi, "/solicitar/show/1399")
	if !strings.Contains(h, "Not available: Radarr/Sonarr is not configured") || strings.Contains(h, "mk-sol-temporadas") {
		t.Error("without Sonarr it must warn and show no form")
	}
}
