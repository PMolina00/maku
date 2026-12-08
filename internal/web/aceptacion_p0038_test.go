package web

import (
	"context"
	"encoding/json"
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

type catalogoP38 struct{}

func (catalogoP38) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{Titulo: "Matrix Nueva", Anio: 1999}, nil
}
func (catalogoP38) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

type entornoPostP38 struct {
	srv     *httptest.Server
	st      *store.Store
	conPerm *http.Cookie
	sinPerm *http.Cookie
}

// entornoPostP38 monta el router con Radarr (sin Sonarr). Datos:
// movie 603 libre; movie 700 en la biblioteca; movie 701 con solicitud pendiente.
func nuevoEntornoPostP38(t *testing.T, servicio bool) entornoPostP38 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p38.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{
			{"media_type": "movie", "id": 603, "title": "Matrix Nueva", "overview": "x", "release_date": "1999-03-30"},
		}})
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
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/p38"})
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
		d.Solicitudes = solicitud.Nuevo(st, catalogoP38{}, agregadorP35{}, nil)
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
	return entornoPostP38{srv: srv, st: st, conPerm: login("ana"), sinPerm: login("luis")}
}

// post envía POST /solicitar; origen vacío = mismo origen del servidor.
func (e entornoPostP38) post(t *testing.T, ck *http.Cookie, origen string, datos url.Values) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+"/solicitar", strings.NewReader(datos.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origen == "" {
		origen = e.srv.URL
	}
	req.Header.Set("Origin", origen)
	req.AddCookie(ck)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header, string(b)
}

func (e entornoPostP38) pendientes(t *testing.T) int {
	t.Helper()
	xs, err := e.st.SolicitudesPorEstado("pendiente")
	if err != nil {
		t.Fatal(err)
	}
	return len(xs)
}

func datosP38(kind, id string) url.Values { return url.Values{"kind": {kind}, "tmdb_id": {id}} }

// CA-2: POST válido registra una solicitud (Pedir una vez) y redirige 303 a /solicitudes.
func TestAceptacionP38CA2Pedir(t *testing.T) {
	e := nuevoEntornoPostP38(t, true)
	antes := e.pendientes(t)
	estado, cab, _ := e.post(t, e.conPerm, "", datosP38("movie", "603"))
	if estado != http.StatusSeeOther || cab.Get("Location") != "/solicitudes" {
		t.Errorf("estado %d Location %q, quería 303 y /solicitudes", estado, cab.Get("Location"))
	}
	if n := e.pendientes(t); n != antes+1 {
		t.Errorf("solicitudes pendientes %d, quería %d", n, antes+1)
	}
	xs, _ := e.st.SolicitudesPorEstado("pendiente")
	var hay bool
	for _, x := range xs {
		if x.Kind == "movie" && x.TMDBID == 603 {
			hay = true
		}
	}
	if !hay {
		t.Error("no se registró la solicitud de movie 603")
	}
}

// CA-3: sin permiso o con Origin ajeno, 403 y sin solicitud nueva.
func TestAceptacionP38CA3Rechazos(t *testing.T) {
	casos := []struct {
		nombre  string
		sinPerm bool
		origen  string
	}{
		{"sin permiso", true, ""},
		{"origen ajeno", false, "http://otro.example"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := nuevoEntornoPostP38(t, true)
			antes := e.pendientes(t)
			ck := e.conPerm
			if c.sinPerm {
				ck = e.sinPerm
			}
			estado, _, _ := e.post(t, ck, c.origen, datosP38("movie", "603"))
			if estado != http.StatusForbidden {
				t.Errorf("estado %d, quería 403", estado)
			}
			if n := e.pendientes(t); n != antes {
				t.Errorf("Pedir se llamó: %d pendientes, quería %d", n, antes)
			}
		})
	}
}

// CA-4: con el servicio desactivado (nil), 503 con mensaje en español.
func TestAceptacionP38CA4ServicioDesactivado(t *testing.T) {
	e := nuevoEntornoPostP38(t, false)
	estado, _, cuerpo := e.post(t, e.conPerm, "", datosP38("movie", "603"))
	if estado != http.StatusServiceUnavailable {
		t.Errorf("estado %d, quería 503", estado)
	}
	if !strings.Contains(strings.ToLower(cuerpo), "solicitudes no están disponibles") {
		t.Errorf("falta el mensaje de solicitudes no disponibles: %q", cuerpo)
	}
}

// CA-5: ErrYaDisponible, ErrYaSolicitada y ErrSinDestino vuelven a la búsqueda con 409 y mensaje distinto.
func TestAceptacionP38CA5ErroresDePedir(t *testing.T) {
	e := nuevoEntornoPostP38(t, true)
	antes := e.pendientes(t)
	base := func() string {
		req, _ := http.NewRequest("GET", e.srv.URL+"/solicitar", nil)
		req.AddCookie(e.conPerm)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b)
	}()
	casos := []struct {
		nombre string
		kind   string
		id     string
	}{
		{"ya disponible", "movie", "700"},
		{"ya solicitada", "movie", "701"},
		{"sin destino", "show", "800"},
	}
	vistos := map[string]string{}
	for _, c := range casos {
		estado, _, cuerpo := e.post(t, e.conPerm, "", datosP38(c.kind, c.id))
		if estado != http.StatusConflict {
			t.Errorf("%s: estado %d, quería 409", c.nombre, estado)
		}
		if !strings.Contains(cuerpo, `name="q"`) {
			t.Errorf("%s: no es la pantalla de búsqueda", c.nombre)
		}
		if cuerpo == base {
			t.Errorf("%s: no muestra ningún mensaje", c.nombre)
		}
		if otro, ok := vistos[cuerpo]; ok {
			t.Errorf("%s: mismo mensaje que %s", c.nombre, otro)
		}
		vistos[cuerpo] = c.nombre
	}
	if n := e.pendientes(t); n != antes {
		t.Errorf("los errores no deben crear solicitudes: %d pendientes, quería %d", n, antes)
	}
}
