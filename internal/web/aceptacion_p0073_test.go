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
	ana, luis *http.Cookie // ana puede solicitar, luis no
	llamadas  *int32
}

type opcionesP73 struct {
	sinTMDB, sinSolicitudes, sinRadarr bool
}

// TMDB falso:
//
//	movie 603 runtime 136, 604 runtime 45, 605 runtime 0 (solicitables)
//	movie 700 en la biblioteca, 701 ya solicitada (pendiente); movie 999 -> 404
//	show 801 temporadas 0,1,2; show 802 temporadas 0,1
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
			t.Fatalf("login %s: %d con %d cookies", usuario, r.StatusCode, len(r.Cookies()))
		}
		*dst = r.Cookies()[0]
	}
	return e
}

// get hace GET sin seguir redirecciones; c nil = sin sesión.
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
			t.Errorf("%s: falta %q en %s", ctx, s, cuerpo)
		}
	}
}

func noContieneP73(t *testing.T, ctx, cuerpo string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if strings.Contains(cuerpo, s) {
			t.Errorf("%s: no debería contener %q en %s", ctx, s, cuerpo)
		}
	}
}

// CA-1: contenido de la ficha de película y de serie, imágenes por el proxy, sin tmdb.org, hoja enlazada.
func TestAceptacionP73CA1Contenido(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	for _, ruta := range []string{"/solicitar/movie/603", "/solicitar/show/801"} {
		estado, cuerpo, _ := e.get(t, e.ana, ruta)
		if estado != http.StatusOK {
			t.Fatalf("%s: estado %d", ruta, estado)
		}
		contieneP73(t, "CA-1 "+ruta, cuerpo,
			`<article class="mk-sol-detalle"`, "<h1", "</h1>",
			`src="`+ui.URLImagenTMDB("w342", "/p.jpg")+`"`,
			`src="`+ui.URLImagenTMDB("w780", "/f.jpg")+`"`,
			"alt=", "width=", "height=",
			sinopsisP73, "Géneros: ", "Acción", "Drama",
			`href="/solicitar"`, "Volver a Solicitar",
			`href="`+assets.URLSolicitarCSS+`"`)
		noContieneP73(t, "CA-1 "+ruta, cuerpo, "tmdb.org")
	}
	_, peli, _ := e.get(t, e.ana, "/solicitar/movie/603")
	contieneP73(t, "CA-1 película", peli, "Peli 603", "1999")
	_, serie, _ := e.get(t, e.ana, "/solicitar/show/801")
	contieneP73(t, "CA-1 serie", serie, "Serie 801", "2010")
}

// CA-2: duración de película y número de temporadas (solo las de número > 0).
func TestAceptacionP73CA2DuracionTemporadas(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	casos := []struct {
		ruta     string
		quiere   string
		noQuiere string
	}{
		{"/solicitar/movie/603", "Duración: 2 h 16 min", ""},
		{"/solicitar/movie/604", "Duración: 45 min", ""},
		{"/solicitar/movie/605", "", "Duración:"},
		{"/solicitar/show/801", "2 temporadas", "3 temporadas"},
		{"/solicitar/show/802", "1 temporada", "2 temporadas"},
	}
	for _, c := range casos {
		_, cuerpo, _ := e.get(t, e.ana, c.ruta)
		if c.quiere != "" {
			contieneP73(t, "CA-2 "+c.ruta, cuerpo, c.quiere)
		}
		if c.noQuiere != "" {
			noContieneP73(t, "CA-2 "+c.ruta, cuerpo, c.noQuiere)
		}
	}
}

// CA-3: estado en maku y formulario según situación y permiso.
func TestAceptacionP73CA3Estado(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	_, nueva, _ := e.get(t, e.ana, "/solicitar/movie/603")
	contieneP73(t, "CA-3 solicitable con permiso", nueva, `method="POST"`, `action="/solicitar"`, `name="kind"`, `value="movie"`, `name="tmdb_id"`, `value="603"`, "Solicitar")
	noContieneP73(t, "CA-3 solicitable con permiso", nueva, "Tu cuenta no puede solicitar contenido.")

	_, ya, _ := e.get(t, e.ana, "/solicitar/movie/700")
	contieneP73(t, "CA-3 ya está", ya, "Ya está", `href="/title/`)
	noContieneP73(t, "CA-3 ya está", ya, `action="/solicitar"`)

	_, pedida, _ := e.get(t, e.ana, "/solicitar/movie/701")
	contieneP73(t, "CA-3 ya solicitada", pedida, "Ya solicitada: pendiente")
	noContieneP73(t, "CA-3 ya solicitada", pedida, `action="/solicitar"`)

	estado, sin, _ := e.get(t, e.luis, "/solicitar/movie/603")
	if estado != http.StatusOK {
		t.Fatalf("sin permiso: estado %d", estado)
	}
	contieneP73(t, "CA-3 sin permiso", sin, "Tu cuenta no puede solicitar contenido.", "Peli 603")
	noContieneP73(t, "CA-3 sin permiso", sin, `action="/solicitar"`, "Volver a Solicitar")

	e2 := entornoDetalleP73(t, opcionesP73{sinRadarr: true})
	_, nd, _ := e2.get(t, e2.ana, "/solicitar/movie/603")
	contieneP73(t, "CA-3 no disponible", nd, "No disponible: falta configurar Radarr/Sonarr")
	noContieneP73(t, "CA-3 no disponible", nd, `action="/solicitar"`)
}

// CA-4: errores y redirección sin sesión.
func TestAceptacionP73CA4Errores(t *testing.T) {
	e := entornoDetalleP73(t, opcionesP73{})
	for _, ruta := range []string{"/solicitar/person/5", "/solicitar/movie/0", "/solicitar/movie/-3", "/solicitar/movie/abc", "/solicitar/show/0"} {
		antes := atomic.LoadInt32(e.llamadas)
		estado, _, _ := e.get(t, e.ana, ruta)
		if estado != http.StatusNotFound {
			t.Errorf("CA-4 %s: estado %d, quería 404", ruta, estado)
		}
		if n := atomic.LoadInt32(e.llamadas); n != antes {
			t.Errorf("CA-4 %s: %d llamadas a TMDB, quería 0", ruta, n-antes)
		}
	}
	if estado, _, _ := e.get(t, e.ana, "/solicitar/movie/999"); estado != http.StatusNotFound {
		t.Errorf("CA-4 TMDB 404: estado %d", estado)
	}
	estado, _, cab := e.get(t, nil, "/solicitar/movie/603")
	if estado < 300 || estado > 399 || !strings.HasPrefix(cab.Get("Location"), "/login") {
		t.Errorf("CA-4 sin sesión: estado %d, Location %q", estado, cab.Get("Location"))
	}
	for nombre, o := range map[string]opcionesP73{"TMDB nil": {sinTMDB: true}, "Solicitudes nil": {sinSolicitudes: true}} {
		en := entornoDetalleP73(t, o)
		estado, cuerpo, _ := en.get(t, en.ana, "/solicitar/movie/603")
		if estado != http.StatusServiceUnavailable {
			t.Errorf("CA-4 %s: estado %d, quería 503", nombre, estado)
		}
		contieneP73(t, "CA-4 "+nombre, cuerpo, "Las solicitudes no están disponibles.")
	}
}
