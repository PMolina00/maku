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

// Sinopsis larga de 500 caracteres (CA-2).
var sinopsisP35 = strings.Repeat("a", 500)

// entornoSolicitarP35 monta el router con un TMDB falso que devuelve cuatro resultados:
//
//	movie 603 "Matrix Nueva" (1999, sinopsis larga)  -> sin biblioteca ni solicitud, Radarr configurado: Solicitar
//	movie 700 "Titulo Biblioteca"                    -> en la biblioteca: Ya está
//	movie 701 "Titulo Pedido"                        -> solicitud pendiente: Ya solicitada
//	show  800 "Serie Sin Destino" (2010)             -> sin Sonarr: No disponible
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
		d.Solicitudes = solicitud.Nuevo(st, nil, agregadorP35{}, nil) // Radarr sí, Sonarr no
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
			t.Fatalf("login de %s: %d con %d cookies", usuario, r.StatusCode, len(r.Cookies()))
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

// CA-1: sin el permiso "solicitar" 403 y sin resultados; con el permiso 200.
func TestAceptacionP35CA1Permiso(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=matrix"} {
		estado, cuerpo := e.get(t, ruta, e.sinPerm)
		if estado != http.StatusForbidden {
			t.Errorf("%s sin permiso: %d, quería 403", ruta, estado)
		}
		if strings.Contains(cuerpo, "Matrix Nueva") {
			t.Errorf("%s sin permiso muestra resultados", ruta)
		}
		if estado, _ := e.get(t, ruta, e.conPerm); estado != http.StatusOK {
			t.Errorf("%s con permiso: %d, quería 200", ruta, estado)
		}
	}
	if *e.busquedas != 1 {
		t.Errorf("TMDB debía consultarse solo para la cuenta con permiso: %d consultas", *e.busquedas)
	}
}

// CA-2: sin q solo buscador; con q resultados con título, año, tipo y sinopsis recortada.
func TestAceptacionP35CA2Buscador(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=", "/solicitar?q=%20%20"} {
		estado, cuerpo := e.get(t, ruta, e.conPerm)
		if estado != http.StatusOK || !strings.Contains(cuerpo, `name="q"`) {
			t.Errorf("%s: estado %d, sin formulario de búsqueda", ruta, estado)
		}
		if strings.Contains(cuerpo, "Matrix Nueva") || strings.Contains(cuerpo, `action="/solicitar"`) {
			t.Errorf("%s no debe mostrar resultados", ruta)
		}
	}
	if *e.busquedas != 0 {
		t.Errorf("sin q no se consulta TMDB: %d consultas", *e.busquedas)
	}

	estado, cuerpo := e.get(t, "/solicitar?q=matrix", e.conPerm)
	if estado != http.StatusOK {
		t.Fatalf("estado %d", estado)
	}
	for _, s := range []string{"Matrix Nueva", "1999", "Película", "Serie Sin Destino", "2010", "Serie", "Titulo Biblioteca", "Titulo Pedido", "aaaa", "…"} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("la página no contiene %q", s)
		}
	}
	if strings.Contains(cuerpo, strings.Repeat("a", 201)) {
		t.Error("la sinopsis de 500 caracteres aparece sin recortar")
	}
}

// CA-3: "Ya está" con enlace a la ficha y "Ya solicitada" con estado, sin botón en ninguno.
func TestAceptacionP35CA3YaEstaYYaSolicitada(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	estado, cuerpo := e.get(t, "/solicitar?q=matrix", e.conPerm)
	if estado != http.StatusOK {
		t.Fatalf("estado %d", estado)
	}
	if n := strings.Count(cuerpo, "Ya está"); n != 1 {
		t.Errorf(`"Ya está" aparece %d veces, quería 1`, n)
	}
	if want := fmt.Sprintf(`href="/title/%d"`, e.fichaID); !strings.Contains(cuerpo, want) {
		t.Errorf("falta el enlace a la ficha %s", want)
	}
	if n := strings.Count(cuerpo, "Ya solicitada"); n != 1 {
		t.Errorf(`"Ya solicitada" aparece %d veces, quería 1`, n)
	}
	if !strings.Contains(cuerpo, "pendiente") {
		t.Error("falta el estado de la solicitud (pendiente)")
	}
	// Solo el resultado Matrix Nueva (603) lleva formulario: los otros tres no tienen botón.
	if n := strings.Count(cuerpo, `action="/solicitar"`); n != 1 {
		t.Errorf("hay %d formularios de solicitud, quería 1", n)
	}
	for _, id := range []string{`value="700"`, `value="701"`, `value="800"`} {
		if strings.Contains(cuerpo, id) {
			t.Errorf("un resultado sin situación Solicitar envía %s", id)
		}
	}
}

// CA-4: "No disponible" sin botón si el tipo no tiene destino; formulario POST con kind y tmdb_id si lo tiene.
func TestAceptacionP35CA4NoDisponibleYSolicitar(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	estado, cuerpo := e.get(t, "/solicitar?q=matrix", e.conPerm)
	if estado != http.StatusOK {
		t.Fatalf("estado %d", estado)
	}
	if n := strings.Count(cuerpo, "No disponible: falta configurar Radarr/Sonarr"); n != 1 {
		t.Errorf(`"No disponible…" aparece %d veces, quería 1 (la serie, sin Sonarr)`, n)
	}
	if n := strings.Count(cuerpo, `action="/solicitar"`); n != 1 {
		t.Fatalf("hay %d formularios, quería 1 (la película, con Radarr)", n)
	}
	minus := strings.ToLower(cuerpo)
	for _, s := range []string{`method="post"`, `name="kind"`, `value="movie"`, `name="tmdb_id"`, `value="603"`, "Solicitar"} {
		if !strings.Contains(minus, strings.ToLower(s)) {
			t.Errorf("el formulario no contiene %s", s)
		}
	}
	if strings.Contains(cuerpo, `value="show"`) {
		t.Error("la serie sin destino no debe enviar formulario")
	}
}

// CA-5: con el servicio de solicitudes desactivado, 503 con mensaje visible.
func TestAceptacionP35CA5ServicioDesactivado(t *testing.T) {
	e := entornoSolicitarP35(t, false)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=matrix"} {
		estado, cuerpo := e.get(t, ruta, e.conPerm)
		if estado != http.StatusServiceUnavailable {
			t.Errorf("%s: %d, quería 503", ruta, estado)
		}
		if !strings.Contains(strings.ToLower(cuerpo), "solicitudes no están disponibles") {
			t.Errorf("%s: falta el mensaje de que las solicitudes no están disponibles: %q", ruta, cuerpo)
		}
	}
}
