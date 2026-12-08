package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
)

const aperturaTarjetaTarj = `<li class="mk-tarj mk-sol-res"`

// entornoTarjetas monta el router con un TMDB falso para «matrix» y devuelve una función GET con sesión.
func entornoTarjetas(t *testing.T) func(ruta string) (int, string) {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/tarj.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res := []map[string]any{
			{"media_type": "movie", "id": 603, "title": "Matrix Con Poster", "overview": strings.Repeat("z", 250), "release_date": "1999-03-30", "poster_path": "/abc.jpg"},
			{"media_type": "movie", "id": 604, "title": "Matrix Sin Poster", "overview": "corta", "release_date": "2000-01-01"},
			{"media_type": "tv", "id": 801, "name": "Serie Nueva", "overview": "corta", "first_air_date": "2010-05-05"},
			{"media_type": "tv", "id": 802, "name": "Serie Pedida", "overview": "corta", "first_air_date": "2011-05-05"},
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": res})
	}))
	t.Cleanup(ts.Close)

	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: string(h), Rol: "admin", Administrar: true, Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: id, Kind: "show", TMDBID: 802, Titulo: "Serie Pedida", Estado: "pendiente"}); err != nil {
		t.Fatal(err)
	}

	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest,
		TMDB: &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()}}
	d.Solicitudes = solicitud.Nuevo(st, nil, agregadorP35{}, agregadorP35{})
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
	cookie := r.Cookies()[0]
	return func(ruta string) (int, string) {
		req, _ := http.NewRequest("GET", srv.URL+ruta, nil)
		req.AddCookie(cookie)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}
}

// tarjetaDe devuelve el HTML de la tarjeta que contiene el título.
func tarjetaDe(t *testing.T, cuerpo, titulo string) string {
	t.Helper()
	for _, p := range strings.Split(cuerpo, aperturaTarjetaTarj)[1:] {
		if fin := strings.Index(p, "</li>"); fin >= 0 {
			p = p[:fin]
		}
		if strings.Contains(p, titulo) {
			return p
		}
	}
	t.Fatalf("no hay tarjeta con el título %q", titulo)
	return ""
}

func TestSolicitarTarjetasHTTP(t *testing.T) {
	get := entornoTarjetas(t)
	estado, cuerpo := get("/solicitar?q=matrix")
	if estado != http.StatusOK {
		t.Fatalf("estado %d", estado)
	}
	if strings.Contains(cuerpo, "tmdb.org") {
		t.Error("la página contiene tmdb.org")
	}
	_, admin := get("/admin")
	_, sinBusqueda := get("/solicitar")

	casos := []struct {
		nombre     string
		html       string
		contiene   []string
		noContiene []string
	}{
		{"CA-1 lista y enlace", cuerpo, []string{`<ul class="mk-lista mk-sol-lista"`, `<a class="mk-sol-enlace" href="/solicitar/movie/603">`}, nil},
		{"CA-2 sinopsis recortada", tarjetaDe(t, cuerpo, "Matrix Con Poster"),
			[]string{"1999", "Película", strings.Repeat("z", 200) + "…"}, []string{strings.Repeat("z", 201)}},
		{"CA-3 con póster", tarjetaDe(t, cuerpo, "Matrix Con Poster"),
			[]string{`<img class="mk-sol-poster" src="/solicitar/img/w342/abc.jpg" alt="" width="342" height="513" loading="lazy">`}, nil},
		{"CA-4 sin póster", tarjetaDe(t, cuerpo, "Matrix Sin Poster"),
			[]string{`<span class="dp-poster p23 mk-sol-poster" aria-hidden="true">Matrix Sin Poster`}, []string{"<img"}},
		{"CA-5 película solicitable", tarjetaDe(t, cuerpo, "Matrix Sin Poster"),
			[]string{`action="/solicitar"`, `value="604"`, "Solicitar"}, nil},
		{"CA-6 serie nueva", tarjetaDe(t, cuerpo, "Serie Nueva"),
			[]string{`href="/solicitar/show/801"`, "Elegir temporadas"}, []string{`action="/solicitar"`, "Película"}},
		{"CA-6 serie pedida", tarjetaDe(t, cuerpo, "Serie Pedida"),
			[]string{"Ya solicitada: pendiente", "Pedir más temporadas"}, []string{`action="/solicitar"`, "Elegir temporadas", "Película"}},
		{"CA-7 link en solicitar", sinBusqueda, []string{`<link rel="stylesheet" href="` + assets.URLSolicitarCSS + `">`}, nil},
		{"CA-7 sin link en admin", admin, nil, []string{"solicitar.css"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			for _, s := range c.contiene {
				if !strings.Contains(c.html, s) {
					t.Errorf("falta %q en %s", s, c.html)
				}
			}
			for _, s := range c.noContiene {
				if strings.Contains(c.html, s) {
					t.Errorf("sobra %q en %s", s, c.html)
				}
			}
		})
	}
	if estado, css := get(assets.URLSolicitarCSS); estado != http.StatusOK || strings.TrimSpace(css) == "" {
		t.Errorf("CA-7 GET %s: estado %d, vacío=%v", assets.URLSolicitarCSS, estado, strings.TrimSpace(css) == "")
	}
}
