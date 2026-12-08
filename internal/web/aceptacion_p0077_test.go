package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	filaP77    = `<section class="mk-sol-fila"`
	tarjetaP77 = `<li class="mk-tarj mk-sol-res"`
)

type logP77 struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logP77) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *logP77) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

// entornoP77: TMDB falso con 12 películas (1001-1012) y 3 series (2001-2003) en tendencia.
// movie 1003 está en la biblioteca y movie 1004 tiene solicitud pendiente.
type entornoP77 struct {
	srv       *httptest.Server
	st        *store.Store
	cookie    *http.Cookie
	tendencia atomic.Int32 // peticiones a /3/trending/
	estado    atomic.Int32 // estado que responde a las tendencias (0 = 200)
	log       *logP77
}

func nuevoEntornoP77(t *testing.T, sinTMDB bool) *entornoP77 {
	t.Helper()
	e := &entornoP77{log: &logP77{}}
	st, err := store.Abrir(t.TempDir() + "/p77.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	e.st = st

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/3/trending/") {
			e.tendencia.Add(1)
			if c := int(e.estado.Load()); c != 0 {
				http.Error(w, "fallo", c)
				return
			}
			var res []map[string]any
			for i := 1; i <= 12; i++ {
				res = append(res, map[string]any{"media_type": "movie", "id": 1000 + i, "title": fmt.Sprintf("Peli-%d-x", 1000+i), "overview": "o", "release_date": "2000-01-01"})
			}
			for i := 1; i <= 3; i++ {
				res = append(res, map[string]any{"media_type": "tv", "id": 2000 + i, "name": fmt.Sprintf("Serie-%d-x", 2000+i), "overview": "o", "first_air_date": "2001-01-01"})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"results": res})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{
			{"media_type": "movie", "id": 603, "title": "Matrix Nueva", "overview": "x", "release_date": "1999-03-30"},
		}})
	}))
	t.Cleanup(ts.Close)

	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/p77"})
	if err != nil {
		t.Fatal(err)
	}
	ficha, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "En biblioteca", Year: 2000})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: ficha, TmdbID: 1003, Titulo: "En biblioteca"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: id, Kind: "movie", TMDBID: 1004, Titulo: "Pedida", Estado: "pendiente"}); err != nil {
		t.Fatal(err)
	}

	d := Deps{Logger: slog.New(slog.NewTextHandler(e.log, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest}
	if !sinTMDB {
		d.TMDB = &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()}
	}
	d.Solicitudes = solicitud.Nuevo(st, catalogoP38{}, agregadorP35{}, agregadorP35{})
	e.srv = httptest.NewServer(NuevoRouter(d))
	t.Cleanup(e.srv.Close)

	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(e.srv.URL+"/login", url.Values{"usuario": {"ana"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login: %d con %d cookies", r.StatusCode, len(r.Cookies()))
	}
	e.cookie = r.Cookies()[0]
	return e
}

func (e *entornoP77) get(t *testing.T, ruta string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+ruta, nil)
	req.AddCookie(e.cookie)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func (e *entornoP77) post(t *testing.T, kind string, id int) (int, string) {
	t.Helper()
	datos := url.Values{"kind": {kind}, "tmdb_id": {fmt.Sprint(id)}}
	req, _ := http.NewRequest("POST", e.srv.URL+"/solicitar", strings.NewReader(datos.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", e.srv.URL)
	req.AddCookie(e.cookie)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

// filasP77 devuelve el HTML de cada fila mk-sol-fila.
func filasP77(cuerpo string) []string {
	partes := strings.Split(cuerpo, filaP77)[1:]
	for i, p := range partes {
		if fin := strings.Index(p, "</section>"); fin >= 0 {
			partes[i] = p[:fin]
		}
	}
	return partes
}

// CA-1: dos filas en orden, con su título, solo de su tipo y máximo 10 tarjetas.
func TestAceptacionP77CA1Filas(t *testing.T) {
	for i, ruta := range []string{"/solicitar", "/solicitar?q=%20%20", "/solicitar?parcial=1"} {
		t.Run(fmt.Sprintf("caso%d", i), func(t *testing.T) {
			e := nuevoEntornoP77(t, false)
			estado, cuerpo := e.get(t, ruta)
			if estado != http.StatusOK {
				t.Fatalf("estado %d", estado)
			}
			filas := filasP77(cuerpo)
			if len(filas) != 2 {
				t.Fatalf("%d filas, quería 2", len(filas))
			}
			if !strings.Contains(filas[0], "Películas en tendencia") || !strings.Contains(filas[1], "Series en tendencia") {
				t.Errorf("títulos u orden incorrectos: %q / %q", filas[0], filas[1])
			}
			for i, f := range filas {
				if !strings.Contains(f, "mk-sol-lista") {
					t.Errorf("fila %d sin la cuadrícula mk-sol-lista", i)
				}
			}
			if n := strings.Count(filas[0], tarjetaP77); n != 10 {
				t.Errorf("películas: %d tarjetas, quería 10 (había 12 en tendencia, 2 excluidas)", n)
			}
			if strings.Contains(filas[0], "Serie-") || strings.Contains(filas[1], "Peli-") {
				t.Error("una fila contiene resultados del otro tipo")
			}
			if n := strings.Count(filas[1], tarjetaP77); n != 3 {
				t.Errorf("series: %d tarjetas, quería 3", n)
			}
		})
	}
}

// CA-2: exclusión por biblioteca y solicitud activa, en cada petición aunque haya caché; fila vacía omitida.
func TestAceptacionP77CA2Exclusiones(t *testing.T) {
	e := nuevoEntornoP77(t, false)
	_, cuerpo := e.get(t, "/solicitar")
	for _, x := range []string{"Peli-1003-x", "Peli-1004-x"} {
		if strings.Contains(cuerpo, x) {
			t.Errorf("%s debería estar excluida", x)
		}
	}
	if !strings.Contains(cuerpo, "Peli-1001-x") || !strings.Contains(cuerpo, "Peli-1002-x") {
		t.Error("faltan películas no excluidas")
	}

	if estado, _ := e.post(t, "movie", 1001); estado != http.StatusSeeOther {
		t.Fatalf("POST de movie 1001: estado %d, quería 303", estado)
	}
	_, cuerpo = e.get(t, "/solicitar")
	if strings.Contains(cuerpo, "Peli-1001-x") {
		t.Error("la película pedida sigue en destacados")
	}
	if !strings.Contains(cuerpo, "Peli-1002-x") {
		t.Error("desapareció una película no pedida")
	}

	for i := 1; i <= 3; i++ {
		if _, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: 1, Kind: "show", TMDBID: int64(2000 + i), Titulo: "S", Estado: "pendiente"}); err != nil {
			t.Fatal(err)
		}
	}
	_, cuerpo = e.get(t, "/solicitar")
	filas := filasP77(cuerpo)
	if len(filas) != 1 || !strings.Contains(filas[0], "Películas en tendencia") {
		t.Errorf("con todas las series excluidas: %d filas, quería solo la de películas", len(filas))
	}
}

// CA-3 (parte observable por HTTP): visitas seguidas hacen una sola petición; tras un error la página
// carga sin filas y el fallo se recuerda unos minutos (no se reintenta en cada visita).
// El avance del reloj (>6 h, o la espera tras el fallo) no es alcanzable desde fuera del router:
// el reintento lo prueba TestDestacadosCache.
func TestAceptacionP77CA3Cache(t *testing.T) {
	e := nuevoEntornoP77(t, false)
	e.get(t, "/solicitar")
	e.get(t, "/solicitar")
	if n := e.tendencia.Load(); n != 1 {
		t.Errorf("dos visitas hicieron %d peticiones de tendencias, quería 1", n)
	}

	f := nuevoEntornoP77(t, false)
	f.estado.Store(http.StatusInternalServerError)
	f.get(t, "/solicitar")
	f.estado.Store(0)
	_, cuerpo := f.get(t, "/solicitar")
	if n := f.tendencia.Load(); n != 1 {
		t.Errorf("tras un error se hicieron %d peticiones, quería 1 (el fallo se recuerda)", n)
	}
	if len(filasP77(cuerpo)) != 0 {
		t.Error("dentro de la espera tras el fallo no debía haber filas")
	}
}

// CA-4: sin TMDB o con TMDB roto, 200 con buscador y sin filas; con q no se piden tendencias; el 409 no lleva filas.
func TestAceptacionP77CA4Degradacion(t *testing.T) {
	t.Run("TMDB nil", func(t *testing.T) {
		e := nuevoEntornoP77(t, true)
		estado, cuerpo := e.get(t, "/solicitar")
		if estado != http.StatusOK || !strings.Contains(cuerpo, `name="q"`) || len(filasP77(cuerpo)) != 0 {
			t.Errorf("estado %d, buscador=%v, filas=%d", estado, strings.Contains(cuerpo, `name="q"`), len(filasP77(cuerpo)))
		}
	})
	t.Run("TMDB 500", func(t *testing.T) {
		e := nuevoEntornoP77(t, false)
		e.estado.Store(http.StatusInternalServerError)
		estado, cuerpo := e.get(t, "/solicitar")
		if estado != http.StatusOK || !strings.Contains(cuerpo, `name="q"`) || len(filasP77(cuerpo)) != 0 {
			t.Errorf("estado %d, buscador=%v, filas=%d", estado, strings.Contains(cuerpo, `name="q"`), len(filasP77(cuerpo)))
		}
		if strings.TrimSpace(e.log.String()) == "" {
			t.Error("el error no quedó en el log")
		}
	})
	t.Run("con q no se piden tendencias", func(t *testing.T) {
		e := nuevoEntornoP77(t, false)
		if estado, _ := e.get(t, "/solicitar?q=matrix"); estado != http.StatusOK {
			t.Fatalf("estado %d", estado)
		}
		if n := e.tendencia.Load(); n != 0 {
			t.Errorf("%d peticiones de tendencias con q, quería 0", n)
		}
	})
	t.Run("409 sin destacados", func(t *testing.T) {
		e := nuevoEntornoP77(t, false)
		estado, cuerpo := e.post(t, "movie", 1003) // ya está en la biblioteca
		if estado != http.StatusConflict {
			t.Fatalf("estado %d, quería 409", estado)
		}
		if strings.Contains(cuerpo, filaP77) {
			t.Error("el 409 contiene destacados")
		}
	})
}
