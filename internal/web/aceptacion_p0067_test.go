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

type agregadorP67 struct{}

func (agregadorP67) Agregar(context.Context, int64) error { return nil }
func (agregadorP67) Comprobar(context.Context) error      { return nil }

// 250 caracteres distintos de relleno: los 200 primeros y "…" deben verse, el texto entero no.
var sinopsisP67 = strings.Repeat("q", 250)

type entornoP67 struct {
	srv    *httptest.Server
	cookie *http.Cookie
}

// entornoSolicitarP67: TMDB falso para «matrix»:
//
//	movie 603 "Matrix Con Poster" (poster /abc.jpg, sinopsis larga) -> Solicitar
//	movie 604 "Matrix Sin Poster"                                  -> Solicitar
//	movie 700 "Peli Biblioteca"                                    -> Ya está
//	movie 701 "Peli Pedida"                                        -> Ya solicitada
//	show  801 "Serie Nueva"                                        -> Solicitar (con Sonarr) / No disponible (sin)
//	show  802 "Serie Pedida"                                       -> Ya solicitada
//	show  803 "Serie Biblioteca"                                   -> Ya está
func entornoSolicitarP67(t *testing.T, conSonarr bool) entornoP67 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p67.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res := []map[string]any{
			{"media_type": "movie", "id": 603, "title": "Matrix Con Poster", "overview": sinopsisP67, "release_date": "1999-03-30", "poster_path": "/abc.jpg"},
			{"media_type": "movie", "id": 604, "title": "Matrix Sin Poster", "overview": "corta", "release_date": "2000-01-01"},
			{"media_type": "movie", "id": 700, "title": "Peli Biblioteca", "overview": "corta", "release_date": "2001-01-01"},
			{"media_type": "movie", "id": 701, "title": "Peli Pedida", "overview": "corta", "release_date": "2002-01-01"},
			{"media_type": "tv", "id": 801, "name": "Serie Nueva", "overview": "corta", "first_air_date": "2010-05-05"},
			{"media_type": "tv", "id": 802, "name": "Serie Pedida", "overview": "corta", "first_air_date": "2011-05-05"},
			{"media_type": "tv", "id": 803, "name": "Serie Biblioteca", "overview": "corta", "first_air_date": "2012-05-05"},
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": res})
	}))
	t.Cleanup(ts.Close)

	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: string(h), Rol: "admin", Administrar: true, Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		kind string
		tmdb int64
		name string
		year int
	}{{"movie", 700, "Peli Biblioteca", 2001}, {"show", 803, "Serie Biblioteca", 2012}} {
		lib, err := st.InsertarLibrary(store.Library{Kind: k.kind, Root: "/p67" + k.kind})
		if err != nil {
			t.Fatal(err)
		}
		tid, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: k.kind, Name: k.name, Year: k.year})
		if err != nil {
			t.Fatal(err)
		}
		if err := st.GuardarMeta(store.Meta{TitleID: tid, TmdbID: k.tmdb, Titulo: k.name}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []store.Solicitud{
		{CuentaID: id, Kind: "movie", TMDBID: 701, Titulo: "Peli Pedida", Estado: "pendiente"},
		{CuentaID: id, Kind: "show", TMDBID: 802, Titulo: "Serie Pedida", Estado: "pendiente"},
	} {
		if _, err := st.CrearSolicitud(s); err != nil {
			t.Fatal(err)
		}
	}

	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest,
		TMDB: &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()}}
	var sonarr solicitud.Agregador
	if conSonarr {
		sonarr = agregadorP67{}
	}
	d.Solicitudes = solicitud.Nuevo(st, nil, agregadorP67{}, sonarr)
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)

	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"ana"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login: %d con %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return entornoP67{srv: srv, cookie: r.Cookies()[0]}
}

func (e entornoP67) get(t *testing.T, ruta string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+ruta, nil)
	req.AddCookie(e.cookie)
	r, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

const aperturaTarjetaP67 = `<li class="mk-tarj mk-sol-res"`

// tarjetaP67 devuelve el HTML de la tarjeta (li) que contiene el título dado.
func tarjetaP67(t *testing.T, cuerpo, titulo string) string {
	t.Helper()
	partes := strings.Split(cuerpo, aperturaTarjetaP67)[1:]
	for _, p := range partes {
		if fin := strings.Index(p, "</li>"); fin >= 0 {
			p = p[:fin]
		}
		if strings.Contains(p, titulo) {
			return aperturaTarjetaP67 + p
		}
	}
	t.Fatalf("no hay tarjeta con el título %q", titulo)
	return ""
}

func debeContenerP67(t *testing.T, ctx, cuerpo string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("%s: falta %q en %s", ctx, s, cuerpo)
		}
	}
}

func noDebeContenerP67(t *testing.T, ctx, cuerpo string, subs ...string) {
	t.Helper()
	for _, s := range subs {
		if strings.Contains(cuerpo, s) {
			t.Errorf("%s: no debería contener %q en %s", ctx, s, cuerpo)
		}
	}
}

// CA-1: lista, tarjetas y enlace al detalle que envuelve portada y título.
func TestAceptacionP67CA1Tarjetas(t *testing.T) {
	e := entornoSolicitarP67(t, true)
	estado, cuerpo := e.get(t, "/solicitar?q=matrix")
	if estado != http.StatusOK {
		t.Fatalf("estado %d", estado)
	}
	debeContenerP67(t, "CA-1", cuerpo, `<ul class="mk-lista mk-sol-lista"`)
	if n := strings.Count(cuerpo, aperturaTarjetaP67); n < 7 {
		t.Errorf("hay %d tarjetas, quería al menos 7", n)
	}
	casos := []struct{ titulo, href string }{
		{"Matrix Con Poster", "/solicitar/movie/603"},
		{"Matrix Sin Poster", "/solicitar/movie/604"},
		{"Serie Nueva", "/solicitar/show/801"},
		{"Serie Biblioteca", "/solicitar/show/803"},
	}
	for _, c := range casos {
		tj := tarjetaP67(t, cuerpo, c.titulo)
		debeContenerP67(t, "CA-1 "+c.titulo, tj, `<a class="mk-sol-enlace" href="`+c.href+`">`)
		ini := strings.Index(tj, `<a class="mk-sol-enlace"`)
		fin := strings.Index(tj[ini:], "</a>")
		if fin < 0 {
			t.Fatalf("CA-1 %s: enlace sin cerrar", c.titulo)
		}
		enlace := tj[ini : ini+fin]
		debeContenerP67(t, "CA-1 envuelve "+c.titulo, enlace, "mk-sol-poster", c.titulo)
	}
}

// CA-2: línea de año y tipo, sinopsis recortada a 200 + «…», sin el texto completo.
func TestAceptacionP67CA2Sinopsis(t *testing.T) {
	e := entornoSolicitarP67(t, true)
	_, cuerpo := e.get(t, "/solicitar?q=matrix")
	tj := tarjetaP67(t, cuerpo, "Matrix Con Poster")
	debeContenerP67(t, "CA-2", tj, "1999", "Película", strings.Repeat("q", 200)+"…")
	noDebeContenerP67(t, "CA-2", tj, strings.Repeat("q", 201), sinopsisP67)
	debeContenerP67(t, "CA-2 serie", tarjetaP67(t, cuerpo, "Serie Nueva"), "2010", "Serie")
}

// CA-3 y CA-4: póster por el proxy propio o marcador con el título; sin "tmdb.org".
func TestAceptacionP67CA3CA4Poster(t *testing.T) {
	e := entornoSolicitarP67(t, true)
	_, cuerpo := e.get(t, "/solicitar?q=matrix")

	con := tarjetaP67(t, cuerpo, "Matrix Con Poster")
	src := ui.URLImagenTMDB("w342", "/abc.jpg")
	if src != "/solicitar/img/w342/abc.jpg" {
		t.Fatalf("URLImagenTMDB = %q", src)
	}
	debeContenerP67(t, "CA-3", con, `<img class="mk-sol-poster" src="`+src+`" alt="" width="342" height="513" loading="lazy">`)
	noDebeContenerP67(t, "CA-3", cuerpo, "tmdb.org")

	sin := tarjetaP67(t, cuerpo, "Matrix Sin Poster")
	noDebeContenerP67(t, "CA-4", sin, "<img")
	debeContenerP67(t, "CA-4", sin, `<span class="dp-poster p23 mk-sol-poster" aria-hidden="true">`)
	i := strings.Index(sin, `<span class="dp-poster p23 mk-sol-poster" aria-hidden="true">`)
	if i >= 0 && !strings.HasPrefix(sin[i+len(`<span class="dp-poster p23 mk-sol-poster" aria-hidden="true">`):], "Matrix Sin Poster") {
		t.Errorf("CA-4: el marcador no lleva el título como texto: %s", sin)
	}
}

// CA-5: películas como hoy en cada situación.
func TestAceptacionP67CA5Peliculas(t *testing.T) {
	e := entornoSolicitarP67(t, true)
	_, cuerpo := e.get(t, "/solicitar?q=matrix")

	debeContenerP67(t, "CA-5 solicitar", tarjetaP67(t, cuerpo, "Matrix Sin Poster"),
		`action="/solicitar"`, `name="kind"`, `value="movie"`, `name="tmdb_id"`, `value="604"`, "Solicitar")
	ya := tarjetaP67(t, cuerpo, "Peli Biblioteca")
	debeContenerP67(t, "CA-5 ya está", ya, "Ya está", `href="/title/`)
	noDebeContenerP67(t, "CA-5 ya está", ya, `action="/solicitar"`)
	pedida := tarjetaP67(t, cuerpo, "Peli Pedida")
	debeContenerP67(t, "CA-5 ya solicitada", pedida, "Ya solicitada: pendiente")
	noDebeContenerP67(t, "CA-5 ya solicitada", pedida, `action="/solicitar"`)

	// Sin Sonarr, sigue habiendo Radarr; sin Radarr no se prueba aquí (como hoy).
}

// CA-6: las series nunca llevan formulario; enlaces según situación.
func TestAceptacionP67CA6Series(t *testing.T) {
	e := entornoSolicitarP67(t, true)
	_, cuerpo := e.get(t, "/solicitar?q=matrix")

	nueva := tarjetaP67(t, cuerpo, "Serie Nueva")
	debeContenerP67(t, "CA-6 solicitar", nueva, `href="/solicitar/show/801"`, "Elegir temporadas")
	noDebeContenerP67(t, "CA-6 solicitar", nueva, `action="/solicitar"`, "Pedir más temporadas", "Película")

	pedida := tarjetaP67(t, cuerpo, "Serie Pedida")
	debeContenerP67(t, "CA-6 ya solicitada", pedida, "Ya solicitada: pendiente", `href="/solicitar/show/802"`, "Pedir más temporadas")
	noDebeContenerP67(t, "CA-6 ya solicitada", pedida, `action="/solicitar"`, "Elegir temporadas", "Película")

	lib := tarjetaP67(t, cuerpo, "Serie Biblioteca")
	debeContenerP67(t, "CA-6 ya está", lib, "Ya está", "Pedir más temporadas")
	noDebeContenerP67(t, "CA-6 ya está", lib, `action="/solicitar"`, "Elegir temporadas", "Película")

	// Sin Sonarr: No disponible, sin ninguno de los dos enlaces.
	e2 := entornoSolicitarP67(t, false)
	_, cuerpo2 := e2.get(t, "/solicitar?q=matrix")
	nd := tarjetaP67(t, cuerpo2, "Serie Nueva")
	debeContenerP67(t, "CA-6 no disponible", nd, "No disponible: falta configurar Radarr/Sonarr")
	noDebeContenerP67(t, "CA-6 no disponible", nd, "Elegir temporadas", "Pedir más temporadas", `action="/solicitar"`, "Película")
}

// CA-7: la hoja se sirve y solo se enlaza desde Solicitar.
func TestAceptacionP67CA7Hoja(t *testing.T) {
	e := entornoSolicitarP67(t, true)
	url := assets.URLSolicitarCSS
	if !strings.HasPrefix(url, "/assets/solicitar.css") {
		t.Fatalf("URLSolicitarCSS = %q", url)
	}
	if estado, cuerpo := e.get(t, url); estado != http.StatusOK || strings.TrimSpace(cuerpo) == "" {
		t.Errorf("GET %s: estado %d, cuerpo vacío=%v", url, estado, strings.TrimSpace(cuerpo) == "")
	}
	enlace := fmt.Sprintf(`<link rel="stylesheet" href="%s">`, url)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=matrix"} {
		estado, cuerpo := e.get(t, ruta)
		if estado != http.StatusOK {
			t.Fatalf("%s: estado %d", ruta, estado)
		}
		debeContenerP67(t, "CA-7 "+ruta, cuerpo, enlace)
	}
	estado, cuerpo := e.get(t, "/admin")
	if estado != http.StatusOK {
		t.Fatalf("/admin: estado %d", estado)
	}
	noDebeContenerP67(t, "CA-7 /admin", cuerpo, "solicitar.css")
}
