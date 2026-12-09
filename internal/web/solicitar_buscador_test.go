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
)

type agregadorP35 struct{}

func (agregadorP35) Agregar(context.Context, int64) error { return nil }
func (agregadorP35) Comprobar(context.Context) error      { return nil }

type entornoP35 struct {
	srv       *httptest.Server
	conPerm   *http.Cookie
	sinPerm   *http.Cookie
	fichaID   int64
	busquedas *int
}

// Long 500-character synopsis.
var sinopsisP35 = strings.Repeat("a", 500)

// entornoSolicitarP35 mounts the router with a fake TMDB that returns four results:
//
//	movie 603 (1999, long synopsis)  -> not in library or requested, Radarr configured: requestable
//	movie 700                        -> in the library: already available
//	movie 701                        -> pending request: already requested
//	show  800 (2010)                 -> no Sonarr: not available
func entornoSolicitarP35(t *testing.T, servicio bool) entornoP35 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p35.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })

	busquedas := new(int)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/3/trending/") {
			_, _ = io.WriteString(w, `{"results":[]}`)
			return
		}
		*busquedas++
		res := []map[string]any{
			{"media_type": "movie", "id": 603, "title": "Matrix Nueva", "overview": sinopsisP35, "release_date": "1999-03-30"},
			{"media_type": "movie", "id": 700, "title": "Titulo Biblioteca", "overview": "corta", "release_date": "2001-01-01"},
			{"media_type": "movie", "id": 701, "title": "Titulo Pedido", "overview": "corta", "release_date": "2002-01-01"},
			{"media_type": "tv", "id": 800, "name": "Serie Sin Destino", "overview": "corta", "first_air_date": "2010-05-05"},
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": res})
	}))
	t.Cleanup(ts.Close)

	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	conID, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}

	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/p35"})
	if err != nil {
		t.Fatal(err)
	}
	ficha, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Titulo Biblioteca", Year: 2001})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: ficha, TmdbID: 700, Titulo: "Titulo Biblioteca"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: conID, Kind: "movie", TMDBID: 701, Titulo: "Titulo Pedido", Estado: "pendiente"}); err != nil {
		t.Fatal(err)
	}

	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest,
		TMDB: &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()}}
	if servicio {
		d.Solicitudes = solicitud.Nuevo(st, nil, agregadorP35{}, nil) // Radarr yes, Sonarr no
	}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)

	login := func(usuario string) *http.Cookie {
		cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {usuario}, "clave": {"clave"}})
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if len(r.Cookies()) != 1 {
			t.Fatalf("login of %s: %d with %d cookies", usuario, r.StatusCode, len(r.Cookies()))
		}
		return r.Cookies()[0]
	}
	return entornoP35{srv: srv, conPerm: login("ana"), sinPerm: login("luis"), fichaID: ficha, busquedas: busquedas}
}

func (e entornoP35) get(t *testing.T, ruta string, ck *http.Cookie) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+ruta, nil)
	req.AddCookie(ck)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

// Without the "solicitar" permission: 403 and no results; with the permission: 200.
func TestAceptacionPermiso(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=matrix"} {
		estado, cuerpo := e.get(t, ruta, e.sinPerm)
		if estado != http.StatusForbidden {
			t.Errorf("%s without permission: %d, want 403", ruta, estado)
		}
		if strings.Contains(cuerpo, "Matrix Nueva") {
			t.Errorf("%s without permission shows results", ruta)
		}
		if estado, _ := e.get(t, ruta, e.conPerm); estado != http.StatusOK {
			t.Errorf("%s with permission: %d, want 200", ruta, estado)
		}
	}
	if *e.busquedas != 1 {
		t.Errorf("TMDB should be queried only for the account with permission: %d queries", *e.busquedas)
	}
}

// Without q only the search box; with q, results with title, year, type and a trimmed synopsis.
func TestAceptacionBuscador(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=", "/solicitar?q=%20%20"} {
		estado, cuerpo := e.get(t, ruta, e.conPerm)
		if estado != http.StatusOK || !strings.Contains(cuerpo, `name="q"`) {
			t.Errorf("%s: status %d, no search form", ruta, estado)
		}
		if strings.Contains(cuerpo, "Matrix Nueva") || strings.Contains(cuerpo, `action="/solicitar"`) {
			t.Errorf("%s must not show results", ruta)
		}
	}
	if *e.busquedas != 0 {
		t.Errorf("without q TMDB is not queried: %d queries", *e.busquedas)
	}

	estado, cuerpo := e.get(t, "/solicitar?q=matrix", e.conPerm)
	if estado != http.StatusOK {
		t.Fatalf("status %d", estado)
	}
	for _, s := range []string{"Matrix Nueva", "1999", "Movie", "Serie Sin Destino", "2010", "Series", "Titulo Biblioteca", "Titulo Pedido", "aaaa", "…"} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("the page does not contain %q", s)
		}
	}
	if strings.Contains(cuerpo, strings.Repeat("a", 201)) {
		t.Error("the 500-character synopsis appears untrimmed")
	}
}

// "Already available" links to the title page and "Already requested" shows its status, with no button on either.
func TestAceptacionYaEstaYYaSolicitada(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	estado, cuerpo := e.get(t, "/solicitar?q=matrix", e.conPerm)
	if estado != http.StatusOK {
		t.Fatalf("status %d", estado)
	}
	if n := strings.Count(cuerpo, "In library"); n != 1 {
		t.Errorf(`"Already available" appears %d times, want 1`, n)
	}
	if want := fmt.Sprintf(`href="/title/%d"`, e.fichaID); !strings.Contains(cuerpo, want) {
		t.Errorf("missing link to the title page %s", want)
	}
	if n := strings.Count(cuerpo, "Already requested"); n != 1 {
		t.Errorf(`"Already requested" appears %d times, want 1`, n)
	}
	if !strings.Contains(cuerpo, "Pending") {
		t.Error("missing the request state (pending)")
	}
	// Only the new Matrix result (603) has a form: the other three have no button.
	if n := strings.Count(cuerpo, `action="/solicitar"`); n != 1 {
		t.Errorf("there are %d request forms, want 1", n)
	}
	for _, id := range []string{`value="700"`, `value="701"`, `value="800"`} {
		if strings.Contains(cuerpo, id) {
			t.Errorf("a result without the requestable status sends %s", id)
		}
	}
}

// "Not available" with no button if the type has no destination; a POST form with kind and tmdb_id if it does.
func TestAceptacionNoDisponibleYSolicitar(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	estado, cuerpo := e.get(t, "/solicitar?q=matrix", e.conPerm)
	if estado != http.StatusOK {
		t.Fatalf("status %d", estado)
	}
	if n := strings.Count(cuerpo, "Not available: Radarr/Sonarr is not configured"); n != 1 {
		t.Errorf(`"Not available" appears %d times, want 1 (the series, without Sonarr)`, n)
	}
	if n := strings.Count(cuerpo, `action="/solicitar"`); n != 1 {
		t.Fatalf("there are %d forms, want 1 (the movie, with Radarr)", n)
	}
	minus := strings.ToLower(cuerpo)
	for _, s := range []string{`method="post"`, `name="kind"`, `value="movie"`, `name="tmdb_id"`, `value="603"`, "Request"} {
		if !strings.Contains(minus, strings.ToLower(s)) {
			t.Errorf("the form does not contain %s", s)
		}
	}
	if strings.Contains(cuerpo, `value="show"`) {
		t.Error("the series without a destination must not send a form")
	}
}

// With the requests service disabled: 503 with a visible message.
func TestAceptacionSolicitarServicioDesactivado(t *testing.T) {
	e := entornoSolicitarP35(t, false)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=matrix"} {
		estado, cuerpo := e.get(t, ruta, e.conPerm)
		if estado != http.StatusOK {
			t.Errorf("%s: %d, want 200 (explanation page, not an error)", ruta, estado)
		}
		if !strings.Contains(cuerpo, "Requests are not enabled on this server") || strings.Contains(cuerpo, "Something went wrong") {
			t.Errorf("%s: missing the explanation that requests are not enabled: %q", ruta, cuerpo)
		}
	}
}
