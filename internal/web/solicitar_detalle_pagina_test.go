package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

type agregadorP73 struct{}

func (agregadorP73) Agregar(context.Context, int64) error { return nil }
func (agregadorP73) Comprobar(context.Context) error      { return nil }

var sinopsisP73 = strings.Repeat("sinopsis larga ", 40) + "FINAL"

type entornoP73 struct {
	srv       *httptest.Server
	ana, luis *http.Cookie // ana can request, luis cannot
	llamadas  *int32
}

type opcionesP73 struct {
	sinTMDB, sinSolicitudes, sinRadarr bool
}

// Fake TMDB:
//
//	movie 603 runtime 136, 604 runtime 45, 605 runtime 0 (requestable)
//	movie 700 in the library, 701 already requested (pending); movie 999 -> 404
//	show 801 seasons 0,1,2; show 802 seasons 0,1
func entornoDetalleP73(t *testing.T, o opcionesP73) entornoP73 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p73.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })

	var n int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&n, 1)
		peli := func(id, runtime int) map[string]any {
			return map[string]any{"id": id, "title": fmt.Sprintf("Peli %d", id), "overview": sinopsisP73, "release_date": "1999-03-30",
				"runtime": runtime, "poster_path": "/p.jpg", "backdrop_path": "/f.jpg",
				"genres": []map[string]any{{"id": 1, "name": "Acción"}, {"id": 2, "name": "Drama"}}}
		}
		serie := func(id int, temps ...int) map[string]any {
			var ss []map[string]any
			for _, s := range temps {
				ss = append(ss, map[string]any{"season_number": s, "name": fmt.Sprintf("T%d", s), "episode_count": 5, "air_date": "2010-01-01"})
			}
			return map[string]any{"id": id, "name": fmt.Sprintf("Serie %d", id), "overview": sinopsisP73, "first_air_date": "2010-05-05",
				"poster_path": "/p.jpg", "backdrop_path": "/f.jpg", "seasons": ss,
				"genres": []map[string]any{{"id": 1, "name": "Acción"}, {"id": 2, "name": "Drama"}}}
		}
		var cuerpo map[string]any
		switch r.URL.Path {
		case "/3/movie/603", "/3/movie/700", "/3/movie/701":
			var v int
			fmt.Sscan(strings.TrimPrefix(r.URL.Path, "/3/movie/"), &v)
			cuerpo = peli(v, 136)
		case "/3/movie/604":
			cuerpo = peli(604, 45)
		case "/3/movie/605":
			cuerpo = peli(605, 0)
		case "/3/tv/801":
			cuerpo = serie(801, 0, 1, 2)
		case "/3/tv/802":
			cuerpo = serie(802, 0, 1)
		default:
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(cuerpo)
	}))
	t.Cleanup(ts.Close)

	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	ana, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/p73"})
	if err != nil {
		t.Fatal(err)
	}
	tid, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Peli 700", Year: 1999})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: tid, TmdbID: 700, Titulo: "Peli 700"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: ana, Kind: "movie", TMDBID: 701, Titulo: "Peli 701", Estado: "pendiente"}); err != nil {
		t.Fatal(err)
	}

	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest}
	if !o.sinTMDB {
		d.TMDB = &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()}
	}
	if !o.sinSolicitudes {
		var radarr solicitud.Agregador
		if !o.sinRadarr {
			radarr = agregadorP73{}
		}
		d.Solicitudes = solicitud.Nuevo(st, nil, radarr, agregadorP73{})
	}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)

	e := entornoP73{srv: srv, llamadas: &n}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for usuario, dst := range map[string]**http.Cookie{"ana": &e.ana, "luis": &e.luis} {
		r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {usuario}, "clave": {"clave"}})
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if len(r.Cookies()) != 1 {
			t.Fatalf("login %s: %d with %d cookies", usuario, r.StatusCode, len(r.Cookies()))
		}
		*dst = r.Cookies()[0]
	}
	return e
}

// get does a GET without following redirects; c nil = no session.
func (e entornoP73) get(t *testing.T, c *http.Cookie, ruta string) (int, string, http.Header) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+ruta, nil)
	if c != nil {
		req.AddCookie(c)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b), r.Header
}

func contieneP73(t *testing.T, ctx, cuerpo string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("%s: missing %q in %s", ctx, s, cuerpo)
		}
	}
}

func noContieneP73(t *testing.T, ctx, cuerpo string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if strings.Contains(cuerpo, s) {
			t.Errorf("%s: should not contain %q in %s", ctx, s, cuerpo)
		}
	}
}

// Content of the movie and series page, images through the proxy, no tmdb.org, stylesheet linked.
func TestAceptacionContenido(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	for _, ruta := range []string{"/solicitar/movie/603", "/solicitar/show/801"} {
		estado, cuerpo, _ := e.get(t, e.ana, ruta)
		if estado != http.StatusOK {
			t.Fatalf("%s: status %d", ruta, estado)
		}
		contieneP73(t, ruta, cuerpo,
			`<article class="mk-sol-detalle"`, "<h1", "</h1>",
			`src="`+ui.URLImagenTMDB("w342", "/p.jpg")+`"`,
			`src="`+ui.URLImagenTMDB("w780", "/f.jpg")+`"`,
			"alt=", "width=", "height=",
			sinopsisP73, "Genres: ", "Acción", "Drama",
			`href="/solicitar"`, "Back to Request",
			`href="`+assets.URLSolicitarCSS+`"`)
		noContieneP73(t, ruta, cuerpo, "tmdb.org")
	}
	_, peli, _ := e.get(t, e.ana, "/solicitar/movie/603")
	contieneP73(t, "movie", peli, "Peli 603", "1999")
	_, serie, _ := e.get(t, e.ana, "/solicitar/show/801")
	contieneP73(t, "series", serie, "Serie 801", "2010")
}

// Movie runtime and number of seasons (only those numbered > 0).
func TestAceptacionDuracionTemporadas(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	casos := []struct {
		ruta     string
		quiere   string
		noQuiere string
	}{
		{"/solicitar/movie/603", "Runtime: 2 h 16 min", ""},
		{"/solicitar/movie/604", "Runtime: 45 min", ""},
		{"/solicitar/movie/605", "", "Runtime:"},
		{"/solicitar/show/801", "2 seasons", "3 seasons"},
		{"/solicitar/show/802", "1 season", "2 seasons"},
	}
	for _, c := range casos {
		_, cuerpo, _ := e.get(t, e.ana, c.ruta)
		if c.quiere != "" {
			contieneP73(t, c.ruta, cuerpo, c.quiere)
		}
		if c.noQuiere != "" {
			noContieneP73(t, c.ruta, cuerpo, c.noQuiere)
		}
	}
}

// Status in maku and form depending on situation and permission.
func TestAceptacionEstado(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	_, nueva, _ := e.get(t, e.ana, "/solicitar/movie/603")
	contieneP73(t, "requestable with permission", nueva, `method="POST"`, `action="/solicitar"`, `name="kind"`, `value="movie"`, `name="tmdb_id"`, `value="603"`, "Request")
	noContieneP73(t, "requestable with permission", nueva, "Your account cannot request content.")

	_, ya, _ := e.get(t, e.ana, "/solicitar/movie/700")
	contieneP73(t, "already available", ya, "In library", `href="/title/`)
	noContieneP73(t, "already available", ya, `action="/solicitar"`)

	_, pedida, _ := e.get(t, e.ana, "/solicitar/movie/701")
	contieneP73(t, "already requested", pedida, "Already requested: Pending")
	noContieneP73(t, "already requested", pedida, `action="/solicitar"`)

	estado, sin, _ := e.get(t, e.luis, "/solicitar/movie/603")
	if estado != http.StatusOK {
		t.Fatalf("without permission: status %d", estado)
	}
	contieneP73(t, "without permission", sin, "Your account cannot request content.", "Peli 603")
	noContieneP73(t, "without permission", sin, `action="/solicitar"`, "Back to Request")

	e2 := entornoDetalleP73(t, opcionesP73{sinRadarr: true})
	_, nd, _ := e2.get(t, e2.ana, "/solicitar/movie/603")
	contieneP73(t, "not available", nd, "Not available: Radarr/Sonarr is not configured")
	noContieneP73(t, "not available", nd, `action="/solicitar"`)
}

// Errors and redirect without a session.
func TestAceptacionDetalleErrores(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	for _, ruta := range []string{"/solicitar/person/5", "/solicitar/movie/0", "/solicitar/movie/-3", "/solicitar/movie/abc", "/solicitar/show/0"} {
		antes := atomic.LoadInt32(e.llamadas)
		estado, _, _ := e.get(t, e.ana, ruta)
		if estado != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", ruta, estado)
		}
		if n := atomic.LoadInt32(e.llamadas); n != antes {
			t.Errorf("%s: %d TMDB calls, want 0", ruta, n-antes)
		}
	}
	if estado, _, _ := e.get(t, e.ana, "/solicitar/movie/999"); estado != http.StatusNotFound {
		t.Errorf("TMDB 404: status %d", estado)
	}
	estado, _, cab := e.get(t, nil, "/solicitar/movie/603")
	if estado < 300 || estado > 399 || !strings.HasPrefix(cab.Get("Location"), "/login") {
		t.Errorf("without a session: status %d, Location %q", estado, cab.Get("Location"))
	}
	for nombre, o := range map[string]opcionesP73{"TMDB nil": {sinTMDB: true}, "Solicitudes nil": {sinSolicitudes: true}} {
		en := entornoDetalleP73(t, o)
		estado, cuerpo, _ := en.get(t, en.ana, "/solicitar/movie/603")
		if estado != http.StatusOK {
			t.Errorf("%s: status %d, want 200 (explanation page)", nombre, estado)
		}
		contieneP73(t, nombre, cuerpo, "Requests are not enabled on this server")
	}
}
