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
	claveAPIP40 = "CLAVE-API-SECRETA-P40" // gitleaks:allow (valor de prueba)
	urlDestP40  = "http://radarr.interno.p40:7878"
)

// agregadorP40 es un Radarr de pruebas: cuenta las llamadas y falla si err no es nil.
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
		t.Fatalf("login de luis: %d con %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return &entornoP40{srv: srv, st: st, admin: &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp},
		luis: r.Cookies()[0], sofiID: sofi, llamadas: n, proximo: 5000}
}

// solicitud crea una solicitud de sofi (movie) en ese estado y devuelve su id.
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
		t.Fatalf("solicitud %d: ok=%v err=%v", id, ok, err)
	}
	return x
}

// post envía POST a la acción; ck nil = admin; origen vacío = mismo origen.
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

// estadoInicialP40 es el estado en el que cada acción tiene efecto.
func estadoInicialP40(accion string) string {
	switch accion {
	case "reintentar":
		return "fallida"
	}
	return "pendiente"
}

// CA-1: aprobar una pendiente invoca Aprobar una vez, 303 a /admin/solicitudes y queda 'enviada'.
func TestAceptacionP40CA1Aprobar(t *testing.T) {
	e := nuevoEntornoP40(t, nil)
	id := e.solicitud(t, "pendiente", "")
	estado, cab, _ := e.post(t, nil, id, "aprobar", "", nil)
	if estado != http.StatusSeeOther || cab.Get("Location") != "/admin/solicitudes" {
		t.Errorf("estado %d Location %q, quería 303 y /admin/solicitudes", estado, cab.Get("Location"))
	}
	if n := atomic.LoadInt32(e.llamadas); n != 1 {
		t.Errorf("Aprobar envió %d veces, quería 1", n)
	}
	if got := e.estado(t, id).Estado; got != "enviada" {
		t.Errorf("estado %q, quería enviada", got)
	}
}

// CA-2: rechazar con motivo -> 303 y 'rechazada' con ese motivo; motivo vacío o de espacios -> 400 sin cambios.
func TestAceptacionP40CA2Rechazar(t *testing.T) {
	t.Run("motivo válido", func(t *testing.T) {
		e := nuevoEntornoP40(t, nil)
		id := e.solicitud(t, "pendiente", "")
		estado, cab, _ := e.post(t, nil, id, "rechazar", "", url.Values{"motivo": {"Ya la tenemos en otro formato"}})
		if estado != http.StatusSeeOther || cab.Get("Location") != "/admin/solicitudes" {
			t.Errorf("estado %d Location %q, quería 303 y /admin/solicitudes", estado, cab.Get("Location"))
		}
		x := e.estado(t, id)
		if x.Estado != "rechazada" || x.Motivo != "Ya la tenemos en otro formato" {
			t.Errorf("estado %q motivo %q, quería rechazada con el motivo enviado", x.Estado, x.Motivo)
		}
		if n := atomic.LoadInt32(e.llamadas); n != 0 {
			t.Errorf("rechazar no debe enviar nada: %d llamadas", n)
		}
	})
	for _, motivo := range []string{"", "   ", " \t "} {
		t.Run("motivo vacío "+strconv.Quote(motivo), func(t *testing.T) {
			e := nuevoEntornoP40(t, nil)
			id := e.solicitud(t, "pendiente", "")
			estado, _, _ := e.post(t, nil, id, "rechazar", "", url.Values{"motivo": {motivo}})
			if estado != http.StatusBadRequest {
				t.Errorf("estado %d, quería 400", estado)
			}
			if got := e.estado(t, id).Estado; got != "pendiente" {
				t.Errorf("estado %q, quería pendiente", got)
			}
		})
	}
}

// CA-3: reintentar una fallida -> 303 y 'enviada'; en cualquier otro estado -> 409 sin invocar Aprobar.
func TestAceptacionP40CA3Reintentar(t *testing.T) {
	t.Run("fallida", func(t *testing.T) {
		e := nuevoEntornoP40(t, nil)
		id := e.solicitud(t, "fallida", "No se pudo enviar la solicitud al destino")
		estado, cab, _ := e.post(t, nil, id, "reintentar", "", nil)
		if estado != http.StatusSeeOther || cab.Get("Location") != "/admin/solicitudes" {
			t.Errorf("estado %d Location %q, quería 303 y /admin/solicitudes", estado, cab.Get("Location"))
		}
		if n := atomic.LoadInt32(e.llamadas); n != 1 {
			t.Errorf("Aprobar envió %d veces, quería 1", n)
		}
		if got := e.estado(t, id).Estado; got != "enviada" {
			t.Errorf("estado %q, quería enviada", got)
		}
	})
	for _, est := range []string{"pendiente", "enviada", "disponible", "rechazada"} {
		t.Run(est, func(t *testing.T) {
			e := nuevoEntornoP40(t, nil)
			id := e.solicitud(t, est, "")
			estado, _, _ := e.post(t, nil, id, "reintentar", "", nil)
			if estado != http.StatusConflict {
				t.Errorf("estado %d, quería 409", estado)
			}
			if n := atomic.LoadInt32(e.llamadas); n != 0 {
				t.Errorf("Aprobar se invocó %d veces, quería 0", n)
			}
			if got := e.estado(t, id).Estado; got != est {
				t.Errorf("estado %q, quería %q", got, est)
			}
		})
	}
}

// CA-4: si el envío falla al aprobar o reintentar -> 502 con el motivo guardado, sin clave ni URL, y 'fallida'.
func TestAceptacionP40CA4EnvioFallido(t *testing.T) {
	for _, accion := range []string{"aprobar", "reintentar"} {
		t.Run(accion, func(t *testing.T) {
			e := nuevoEntornoP40(t, errors.New("POST "+urlDestP40+"/api/v3/movie?apikey="+claveAPIP40+": connection refused"))
			id := e.solicitud(t, estadoInicialP40(accion), "motivo-previo")
			estado, _, cuerpo := e.post(t, nil, id, accion, "", nil)
			if estado != http.StatusBadGateway {
				t.Errorf("estado %d, quería 502", estado)
			}
			x := e.estado(t, id)
			if x.Estado != "fallida" {
				t.Errorf("estado %q, quería fallida", x.Estado)
			}
			if x.Motivo == "" || !strings.Contains(cuerpo, x.Motivo) {
				t.Errorf("la página no muestra el motivo guardado %q", x.Motivo)
			}
			if !strings.Contains(cuerpo, "Solicitudes") {
				t.Errorf("la respuesta no es la página de solicitudes")
			}
			// El motivo dice qué falló ("Radarr: … connection refused"), pero nunca la clave ni la URL.
			if !strings.HasPrefix(x.Motivo, "Radarr") {
				t.Errorf("el motivo %q no dice qué destino falló", x.Motivo)
			}
			for _, s := range []string{claveAPIP40, urlDestP40} {
				if strings.Contains(cuerpo, s) {
					t.Errorf("el cuerpo filtra %q", s)
				}
			}
		})
	}
}

// CA-5: sin permiso u otro origen -> 403 sin invocar nada ni cambiar estado; id inexistente -> 404.
func TestAceptacionP40CA5Rechazos(t *testing.T) {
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
				{"sin permiso", true, ""},
				{"origen ajeno", false, "http://otro.example"},
			}
			for _, c := range casos {
				ck := e.admin
				if c.sinPer {
					ck = e.luis
				}
				estado, _, _ := e.post(t, ck, id, accion, c.origen, datosAccionP40(accion))
				if estado != http.StatusForbidden {
					t.Errorf("%s: estado %d, quería 403", c.nombre, estado)
				}
				if n := atomic.LoadInt32(e.llamadas); n != 0 {
					t.Errorf("%s: Aprobar se invocó %d veces", c.nombre, n)
				}
				if got := e.estado(t, id).Estado; got != ini {
					t.Errorf("%s: estado %q, quería %q", c.nombre, got, ini)
				}
			}
			if estado, _, _ := e.post(t, nil, 99999, accion, "", datosAccionP40(accion)); estado != http.StatusNotFound {
				t.Errorf("id inexistente: estado %d, quería 404", estado)
			}
		})
	}
}
