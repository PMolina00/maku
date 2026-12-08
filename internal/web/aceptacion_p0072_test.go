package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// getDirectoP72 llama al handler de /solicitar sin pasar por el router.
func getDirectoP72(d Deps, ruta string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	solicitarGET(d)(w, httptest.NewRequest("GET", ruta, nil))
	return w
}

// tmdbRotoP72 devuelve un cliente TMDB que responde 500.
func tmdbRotoP72(t *testing.T) *meta.Cliente {
	t.Helper()
	roto := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	t.Cleanup(roto.Close)
	return &meta.Cliente{Base: roto.URL, BaseImg: roto.URL, Clave: "K", Idioma: "es-MX", HTTP: roto.Client()}
}

// CA-1: fragmento con resultados, vacío sin texto y sin llamar a TMDB.
func TestAceptacionP0072ParcialCA1(t *testing.T) {
	get := entornoTarjetas(t)
	estado, cuerpo := get("/solicitar?q=matrix&parcial=1")
	if estado != http.StatusOK {
		t.Fatalf("estado %d, quería 200", estado)
	}
	if !strings.Contains(cuerpo, aperturaTarjetaTarj) && !strings.Contains(cuerpo, "Sin resultados") {
		t.Errorf("el fragmento no trae tarjetas ni «Sin resultados»: %q", cuerpo)
	}
	for _, no := range []string{"<html", "<nav"} {
		if strings.Contains(strings.ToLower(cuerpo), no) {
			t.Errorf("el fragmento contiene %q", no)
		}
	}

	// Sin texto: cuerpo vacío y 0 llamadas a TMDB.
	var llamadas atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Las tendencias (P-0077) se piden sin q y no cuentan como búsqueda.
		if !strings.HasPrefix(r.URL.Path, "/3/trending/") {
			llamadas.Add(1)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []any{}})
	}))
	defer ts.Close()
	d := Deps{TMDB: &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()},
		Solicitudes: solicitud.Nuevo(nil, nil, nil, nil)}
	w := getDirectoP72(d, "/solicitar?parcial=1")
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "" {
		t.Errorf("sin texto: estado %d, cuerpo %q", w.Code, w.Body.String())
	}
	if n := llamadas.Load(); n != 0 {
		t.Errorf("TMDB recibió %d llamadas, quería 0", n)
	}

	// Errores: igual que la página completa.
	casos := map[string]Deps{
		"tmdb nil":     {TMDB: nil, Solicitudes: solicitud.Nuevo(nil, nil, nil, nil)},
		"tmdb falla":   {TMDB: tmdbRotoP72(t), Solicitudes: solicitud.Nuevo(nil, nil, nil, nil)},
		"sin servicio": {TMDB: tmdbRotoP72(t), Solicitudes: nil},
	}
	for nombre, dd := range casos {
		t.Run(nombre, func(t *testing.T) {
			completa := getDirectoP72(dd, "/solicitar?q=matrix")
			parcial := getDirectoP72(dd, "/solicitar?q=matrix&parcial=1")
			if completa.Code < 500 {
				t.Fatalf("la página completa dio %d, se esperaba 5xx", completa.Code)
			}
			if parcial.Code != completa.Code {
				t.Errorf("parcial %d, la página completa %d", parcial.Code, completa.Code)
			}
		})
	}
	if w := getDirectoP72(casos["sin servicio"], "/solicitar?q=matrix&parcial=1"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("servicio nil: estado %d, quería 503", w.Code)
	}
}

// CA-1: cuenta sin permiso solicitar → 403 también con parcial=1.
func TestAceptacionP0072ParcialSinPermisoCA1(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/p72.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "sin", Hash: string(h), Rol: "usuario", Solicitar: false, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest,
		TMDB: tmdbRotoP72(t), Solicitudes: solicitud.Nuevo(st, nil, agregadorP35{}, agregadorP35{})}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"sin"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login: %d con %d cookies", r.StatusCode, len(r.Cookies()))
	}
	for _, ruta := range []string{"/solicitar?q=matrix", "/solicitar?q=matrix&parcial=1"} {
		req, _ := http.NewRequest("GET", srv.URL+ruta, nil)
		req.AddCookie(r.Cookies()[0])
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s: estado %d, quería 403", ruta, resp.StatusCode)
		}
	}
}

// CA-2: la página completa trae contenedor, anuncio, script y formulario.
func TestAceptacionP0072PaginaCompletaCA2(t *testing.T) {
	get := entornoTarjetas(t)
	for _, ruta := range []string{"/solicitar", "/solicitar?q=matrix"} {
		estado, cuerpo := get(ruta)
		if estado != http.StatusOK {
			t.Fatalf("%s: estado %d", ruta, estado)
		}
		for _, quiere := range []string{
			`<div id="sol-resultados">`,
			`<p id="sol-anuncio" class="mk-solo-lectores" role="status">`,
			`<script defer src="/assets/solicitar.js?v=`,
			`method="get"`,
			`name="q"`,
			`<label`,
		} {
			if !strings.Contains(cuerpo, quiere) {
				t.Errorf("%s: falta %s", ruta, quiere)
			}
		}
		if strings.Contains(cuerpo, `id="resultados"`) {
			t.Errorf("%s: contiene id=\"resultados\"", ruta)
		}
		if !regexp.MustCompile(`/assets/solicitar\.js\?v=[^"'\s>]+`).MatchString(cuerpo) {
			t.Errorf("%s: la versión del script está vacía", ruta)
		}
		if !regexp.MustCompile(`<label[^>]*\bfor="[^"]+"`).MatchString(cuerpo) {
			t.Errorf("%s: la label no está asociada a un campo", ruta)
		}
	}
	_, cuerpo := get("/solicitar?q=matrix")
	if !strings.Contains(cuerpo, aperturaTarjetaTarj) {
		t.Error("con q=matrix la página completa no trae tarjetas")
	}
}

// CA-3: el script publicado contiene los comportamientos pedidos.
func TestAceptacionP0072ScriptCA3(t *testing.T) {
	get := entornoTarjetas(t)
	estado, js := get("/assets/solicitar.js")
	if estado != http.StatusOK {
		t.Fatalf("estado %d, quería 200", estado)
	}
	for _, quiere := range []string{
		"300", "AbortController", "parcial=1", "history.replaceState",
		"/solicitar?parcial=1", "sol-anuncio", "sol-resultados", "AbortError", "/solicitar?q=",
	} {
		if !strings.Contains(js, quiere) {
			t.Errorf("solicitar.js no contiene %q", quiere)
		}
	}
	if !regexp.MustCompile(`(?:length|\.length)\s*<\s*2|>=\s*2`).MatchString(js) {
		t.Error("solicitar.js no muestra el umbral de 2 caracteres")
	}
}
