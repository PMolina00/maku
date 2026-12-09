package web

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	claveAPIP40 = "CLAVE-API-SECRETA-P40" // gitleaks:allow (test value)
	urlDestP40  = "http://radarr.interno.p40:7878"
)

// agregadorP40 is a fake Radarr: it counts calls and fails if err is not nil.
type agregadorP40 struct {
	llamadas *int32
	err      error
}

func (a agregadorP40) Agregar(context.Context, int64) error {
	atomic.AddInt32(a.llamadas, 1)
	return a.err
}
func (agregadorP40) Comprobar(context.Context) error { return nil }

type entornoP40 struct {
	srv      *httptest.Server
	st       *store.Store
	admin    *http.Cookie
	luis     *http.Cookie
	sofiID   int64
	llamadas *int32
	proximo  int64
}

func nuevoEntornoP40(t *testing.T, errEnvio error) *entornoP40 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p40.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	sofi, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	n := new(int32)
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{t.TempDir()}, ClaveHMAC: claveTest,
		Solicitudes: solicitud.Nuevo(st, nil, agregadorP40{llamadas: n, err: errEnvio}, nil)}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)

	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"luis"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login of luis: %d with %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return &entornoP40{srv: srv, st: st, admin: &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp},
		luis: r.Cookies()[0], sofiID: sofi, llamadas: n, proximo: 5000}
}

// solicitud creates a request from sofi (movie) in that status and returns its id.
func (e *entornoP40) solicitud(t *testing.T, estado, motivo string) int64 {
	t.Helper()
	e.proximo++
	id, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: e.sofiID, Kind: "movie", TMDBID: e.proximo, Titulo: "Titulo P40", Estado: "pendiente"})
	if err != nil {
		t.Fatal(err)
	}
	if estado != "pendiente" {
		if err := e.st.CambiarEstadoSolicitud(id, estado, motivo); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

func (e *entornoP40) estado(t *testing.T, id int64) store.Solicitud {
	t.Helper()
	x, ok, err := e.st.SolicitudPorID(id)
	if err != nil || !ok {
		t.Fatalf("request %d: ok=%v err=%v", id, ok, err)
	}
	return x
}

// post sends a POST to the action; ck nil = admin; empty origin = same origin.
func (e *entornoP40) post(t *testing.T, ck *http.Cookie, id int64, accion, origen string, datos url.Values) (int, http.Header, string) {
	t.Helper()
	if ck == nil {
		ck = e.admin
	}
	ruta := e.srv.URL + "/admin/solicitudes/" + strconv.FormatInt(id, 10) + "/" + accion
	req, _ := http.NewRequest("POST", ruta, strings.NewReader(datos.Encode()))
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

func datosAccionP40(accion string) url.Values {
	if accion == "rechazar" {
		return url.Values{"motivo": {"No encaja en la biblioteca"}}
	}
	return url.Values{}
}

// estadoInicialP40 is the status in which each action takes effect.
func estadoInicialP40(accion string) string {
	switch accion {
	case "reintentar":
		return "fallida"
	}
	return "pendiente"
}

// Approving a pending request calls Aprobar once, 303 to /admin/solicitudes and it becomes 'enviada'.
func TestAceptacionAprobar(t *testing.T) {
	e := nuevoEntornoP40(t, nil)
	id := e.solicitud(t, "pendiente", "")
	estado, cab, _ := e.post(t, nil, id, "aprobar", "", nil)
	if estado != http.StatusSeeOther || cab.Get("Location") != "/admin/solicitudes" {
		t.Errorf("status %d Location %q, want 303 and /admin/solicitudes", estado, cab.Get("Location"))
	}
	if n := atomic.LoadInt32(e.llamadas); n != 1 {
		t.Errorf("Aprobar sent %d times, want 1", n)
	}
	if got := e.estado(t, id).Estado; got != "enviada" {
		t.Errorf("state %q, want sent", got)
	}
}

// Rejecting with a reason -> 303 and 'rechazada' with that reason; empty or whitespace-only reason -> 400 with no changes.
func TestAceptacionRechazar(t *testing.T) {
	t.Run("valid reason", func(t *testing.T) {
		e := nuevoEntornoP40(t, nil)
		id := e.solicitud(t, "pendiente", "")
		estado, cab, _ := e.post(t, nil, id, "rechazar", "", url.Values{"motivo": {"Ya la tenemos en otro formato"}})
		if estado != http.StatusSeeOther || cab.Get("Location") != "/admin/solicitudes" {
			t.Errorf("status %d Location %q, want 303 and /admin/solicitudes", estado, cab.Get("Location"))
		}
		x := e.estado(t, id)
		if x.Estado != "rechazada" || x.Motivo != "Ya la tenemos en otro formato" {
			t.Errorf("state %q reason %q, want rejected with the submitted reason", x.Estado, x.Motivo)
		}
		if n := atomic.LoadInt32(e.llamadas); n != 0 {
			t.Errorf("rejecting must not send anything: %d calls", n)
		}
	})
	for _, motivo := range []string{"", "   ", " \t "} {
		t.Run("empty reason "+strconv.Quote(motivo), func(t *testing.T) {
			e := nuevoEntornoP40(t, nil)
			id := e.solicitud(t, "pendiente", "")
			estado, _, _ := e.post(t, nil, id, "rechazar", "", url.Values{"motivo": {motivo}})
			if estado != http.StatusBadRequest {
				t.Errorf("status %d, want 400", estado)
			}
			if got := e.estado(t, id).Estado; got != "pendiente" {
				t.Errorf("state %q, want pending", got)
			}
		})
	}
}

// Retrying a failed request -> 303 and 'enviada'; in any other status -> 409 without calling Aprobar.
func TestAceptacionReintentar(t *testing.T) {
	t.Run("fallida", func(t *testing.T) {
		e := nuevoEntornoP40(t, nil)
		id := e.solicitud(t, "fallida", "No se pudo enviar la solicitud al destino")
		estado, cab, _ := e.post(t, nil, id, "reintentar", "", nil)
		if estado != http.StatusSeeOther || cab.Get("Location") != "/admin/solicitudes" {
			t.Errorf("status %d Location %q, want 303 and /admin/solicitudes", estado, cab.Get("Location"))
		}
		if n := atomic.LoadInt32(e.llamadas); n != 1 {
			t.Errorf("Aprobar sent %d times, want 1", n)
		}
		if got := e.estado(t, id).Estado; got != "enviada" {
			t.Errorf("state %q, want sent", got)
		}
	})
	for _, est := range []string{"pendiente", "enviada", "disponible", "rechazada"} {
		t.Run(est, func(t *testing.T) {
			e := nuevoEntornoP40(t, nil)
			id := e.solicitud(t, est, "")
			estado, _, _ := e.post(t, nil, id, "reintentar", "", nil)
			if estado != http.StatusConflict {
				t.Errorf("status %d, want 409", estado)
			}
			if n := atomic.LoadInt32(e.llamadas); n != 0 {
				t.Errorf("Aprobar was called %d times, want 0", n)
			}
			if got := e.estado(t, id).Estado; got != est {
				t.Errorf("state %q, want %q", got, est)
			}
		})
	}
}

// If sending fails on approve or retry -> 502 with the stored reason, no key or URL, and 'fallida'.
func TestAceptacionEnvioFallido(t *testing.T) {
	for _, accion := range []string{"aprobar", "reintentar"} {
		t.Run(accion, func(t *testing.T) {
			e := nuevoEntornoP40(t, errors.New("POST "+urlDestP40+"/api/v3/movie?apikey="+claveAPIP40+": connection refused"))
			id := e.solicitud(t, estadoInicialP40(accion), "motivo-previo")
			estado, _, cuerpo := e.post(t, nil, id, accion, "", nil)
			if estado != http.StatusBadGateway {
				t.Errorf("status %d, want 502", estado)
			}
			x := e.estado(t, id)
			if x.Estado != "fallida" {
				t.Errorf("state %q, want failed", x.Estado)
			}
			if x.Motivo == "" || !strings.Contains(cuerpo, x.Motivo) {
				t.Errorf("the page does not show the stored reason %q", x.Motivo)
			}
			if !strings.Contains(cuerpo, "Requests") {
				t.Errorf("the response is not the requests page")
			}
			// The reason says what failed ("Radarr: … connection refused"), but never the key or the URL.
			if !strings.HasPrefix(x.Motivo, "Radarr") {
				t.Errorf("the reason %q does not say which destination failed", x.Motivo)
			}
			for _, s := range []string{claveAPIP40, urlDestP40} {
				if strings.Contains(cuerpo, s) {
					t.Errorf("the body leaks %q", s)
				}
			}
		})
	}
}

// Without permission or another origin -> 403 without calling anything or changing state; unknown id -> 404.
func TestAceptacionAccionesSolicitudRechazos(t *testing.T) {
	for _, accion := range []string{"aprobar", "rechazar", "reintentar"} {
		t.Run(accion, func(t *testing.T) {
			e := nuevoEntornoP40(t, nil)
			ini := estadoInicialP40(accion)
			id := e.solicitud(t, ini, "")
			casos := []struct {
				nombre string
				sinPer bool
				origen string
			}{
				{"without permission", true, ""},
				{"origen ajeno", false, "http://otro.example"},
			}
			for _, c := range casos {
				ck := e.admin
				if c.sinPer {
					ck = e.luis
				}
				estado, _, _ := e.post(t, ck, id, accion, c.origen, datosAccionP40(accion))
				if estado != http.StatusForbidden {
					t.Errorf("%s: status %d, want 403", c.nombre, estado)
				}
				if n := atomic.LoadInt32(e.llamadas); n != 0 {
					t.Errorf("%s: Aprobar was called %d times", c.nombre, n)
				}
				if got := e.estado(t, id).Estado; got != ini {
					t.Errorf("%s: state %q, want %q", c.nombre, got, ini)
				}
			}
			if estado, _, _ := e.post(t, nil, 99999, accion, "", datosAccionP40(accion)); estado != http.StatusNotFound {
				t.Errorf("unknown id: status %d, want 404", estado)
			}
		})
	}
}
