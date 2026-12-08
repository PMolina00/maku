package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// radarrP64 es un Radarr de pruebas: cuenta las llamadas y falla las primeras `fallos`.
type radarrP64 struct {
	n      *int32
	fallos int32
}

func (r radarrP64) Agregar(context.Context, int64) error {
	if atomic.AddInt32(r.n, 1) <= r.fallos {
		return errors.New("connection refused")
	}
	return nil
}
func (radarrP64) Comprobar(context.Context) error { return nil }

type entornoP64 struct {
	srv     *httptest.Server
	st      *store.Store
	svc     *solicitud.Servicio
	llamada *int32
	sofi    *http.Cookie // dueña, sin administrar
	luis    *http.Cookie // otra cuenta, sin administrar
	admin   *http.Cookie // con administrar
	sofiID  int64
	adminID int64
	proximo int64
}

// montarP64 arma el servidor; el Radarr falla en la primera llamada y responde bien después.
// Sin servicio (sinSvc) deja Deps.Solicitudes en nil.
func montarP64(t *testing.T, sinSvc bool) *entornoP64 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p64.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	e := &entornoP64{st: st, llamada: new(int32), proximo: 7000}
	if e.sofiID, err = st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err = st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	adm, _, err := st.CuentaPorUsuario("admin")
	if err != nil {
		t.Fatal(err)
	}
	e.adminID = adm.ID
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}
	if !sinSvc {
		e.svc = solicitud.Nuevo(st, nil, radarrP64{n: e.llamada, fallos: 1}, nil)
		d.Solicitudes = e.svc
	}
	e.srv = httptest.NewServer(NuevoRouter(d))
	t.Cleanup(e.srv.Close)
	e.sofi = e.entrarP64(t, "sofi", "clave")
	e.luis = e.entrarP64(t, "luis", "clave")
	e.admin = e.entrarP64(t, "admin", "clave")
	return e
}

func sinRedirP64() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func (e *entornoP64) entrarP64(t *testing.T, usuario, clave string) *http.Cookie {
	t.Helper()
	r, err := sinRedirP64().PostForm(e.srv.URL+"/login", url.Values{"usuario": {usuario}, "clave": {clave}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login de %s: %d con %d cookies", usuario, r.StatusCode, len(r.Cookies()))
	}
	return r.Cookies()[0]
}

// nueva crea una solicitud de la cuenta en ese estado (sin pasar por el destino).
func (e *entornoP64) nueva(t *testing.T, cuenta int64, estado, motivo string) int64 {
	t.Helper()
	e.proximo++
	id, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "movie", TMDBID: e.proximo, Titulo: fmt.Sprintf("Peli P64 %d", e.proximo), Estado: "pendiente"})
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

func (e *entornoP64) estado(t *testing.T, id int64) string {
	t.Helper()
	s, ok, err := e.st.SolicitudPorID(id)
	if err != nil || !ok {
		t.Fatalf("solicitud %d: ok=%v err=%v", id, ok, err)
	}
	return s.Estado
}

// reintentar hace POST /solicitudes/{id}/reintentar; origen vacío = mismo origen.
func (e *entornoP64) reintentar(t *testing.T, ck *http.Cookie, id int64, origen string) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/solicitudes/%d/reintentar", e.srv.URL, id), strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origen == "" {
		origen = e.srv.URL
	}
	req.Header.Set("Origin", origen)
	req.AddCookie(ck)
	r, err := sinRedirP64().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header.Get("Location"), string(b)
}

func (e *entornoP64) lista(t *testing.T, ck *http.Cookie) string {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+"/solicitudes", nil)
	req.AddCookie(ck)
	r, err := sinRedirP64().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /solicitudes: %d", r.StatusCode)
	}
	return string(b)
}

// CA-1: rechazos sin llamar al destino y sin cambiar el estado.
func TestAceptacionP64CA1Rechazos(t *testing.T) {
	t.Run("servicio nil", func(t *testing.T) {
		e := montarP64(t, true)
		if est, _, _ := e.reintentar(t, e.sofi, 1, ""); est != http.StatusServiceUnavailable {
			t.Errorf("estado %d, quería 503", est)
		}
	})
	casos := []struct {
		nombre string
		estado string // de la solicitud de sofi
		quien  string // sofi, luis
		origen string
		quiere int
	}{
		{"origen ajeno", "fallida", "sofi", "http://otro.example", http.StatusForbidden},
		{"fallida de otra cuenta", "fallida", "luis", "", http.StatusForbidden},
		{"pendiente", "pendiente", "sofi", "", http.StatusConflict},
		{"enviada", "enviada", "sofi", "", http.StatusConflict},
		{"disponible", "disponible", "sofi", "", http.StatusConflict},
		{"rechazada", "rechazada", "sofi", "", http.StatusConflict},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := montarP64(t, false)
			id := e.nueva(t, e.sofiID, c.estado, "motivo-previo")
			ck := e.sofi
			if c.quien == "luis" {
				ck = e.luis
			}
			est, _, cuerpo := e.reintentar(t, ck, id, c.origen)
			if est != c.quiere {
				t.Errorf("estado %d, quería %d", est, c.quiere)
			}
			if c.nombre == "fallida de otra cuenta" && !strings.Contains(cuerpo, "<html") {
				t.Errorf("el 403 debía ser la página de error: %q", cuerpo)
			}
			if n := atomic.LoadInt32(e.llamada); n != 0 {
				t.Errorf("el destino recibió %d llamadas, quería 0", n)
			}
			if got := e.estado(t, id); got != c.estado {
				t.Errorf("estado de la solicitud %q, quería %q", got, c.estado)
			}
		})
	}
	t.Run("inexistente", func(t *testing.T) {
		e := montarP64(t, false)
		est, _, _ := e.reintentar(t, e.sofi, 99999, "")
		if est != http.StatusNotFound {
			t.Errorf("estado %d, quería 404", est)
		}
		if n := atomic.LoadInt32(e.llamada); n != 0 {
			t.Errorf("el destino recibió %d llamadas, quería 0", n)
		}
	})
}

// CA-2: reintento de la dueña (falla y luego funciona), nuevo fallo y admin no dueño.
func TestAceptacionP64CA2Reintento(t *testing.T) {
	// fallaPrimero deja una solicitud de sofi en `fallida` tras un primer envío fallido (llamada 1).
	fallaPrimero := func(t *testing.T, e *entornoP64) int64 {
		id := e.nueva(t, e.sofiID, "pendiente", "")
		_ = e.svc.Aprobar(context.Background(), id)
		if got := e.estado(t, id); got != "fallida" {
			t.Fatalf("tras el primer envío: estado %q, quería fallida", got)
		}
		return id
	}
	t.Run("dueña, funciona al reintentar", func(t *testing.T) {
		e := montarP64(t, false)
		id := fallaPrimero(t, e)
		est, loc, _ := e.reintentar(t, e.sofi, id, "")
		if est != http.StatusSeeOther || loc != "/solicitudes" {
			t.Errorf("estado %d Location %q, quería 303 y /solicitudes", est, loc)
		}
		if got := e.estado(t, id); got != "enviada" {
			t.Errorf("estado %q, quería enviada", got)
		}
		if n := atomic.LoadInt32(e.llamada); n != 2 {
			t.Errorf("llamadas a Radarr %d, quería 2", n)
		}
	})
	t.Run("dueña, vuelve a fallar", func(t *testing.T) {
		e := montarP64(t, false)
		e.svc = solicitud.Nuevo(e.st, nil, radarrP64{n: e.llamada, fallos: 2}, nil)
		// Servidor propio con un destino que falla dos veces.
		h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
		a := auth.Nuevo(string(h), e.st)
		srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: e.st,
			Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, Solicitudes: e.svc}))
		t.Cleanup(srv.Close)
		e.srv = srv
		e.sofi = e.entrarP64(t, "sofi", "clave")
		id := fallaPrimero(t, e)
		est, loc, _ := e.reintentar(t, e.sofi, id, "")
		if est != http.StatusSeeOther || loc != "/solicitudes" {
			t.Errorf("estado %d Location %q, quería 303 y /solicitudes", est, loc)
		}
		if got := e.estado(t, id); got != "fallida" {
			t.Errorf("estado %q, quería fallida", got)
		}
	})
	t.Run("admin no dueño", func(t *testing.T) {
		e := montarP64(t, false)
		id := fallaPrimero(t, e)
		est, loc, _ := e.reintentar(t, e.admin, id, "")
		if est != http.StatusSeeOther || loc != "/solicitudes" {
			t.Errorf("estado %d Location %q, quería 303 y /solicitudes", est, loc)
		}
		if got := e.estado(t, id); got != "enviada" {
			t.Errorf("estado %q, quería enviada", got)
		}
	})
}

// CA-3: botón Reintentar solo en fallidas propias; detalle técnico solo con administrar.
func TestAceptacionP64CA3Lista(t *testing.T) {
	e := montarP64(t, false)
	const detalle = "detalle-tecnico-p64-xyz"
	fall := e.nueva(t, e.sofiID, "fallida", detalle)
	otros := []int64{
		e.nueva(t, e.sofiID, "pendiente", ""),
		e.nueva(t, e.sofiID, "enviada", ""),
		e.nueva(t, e.sofiID, "disponible", ""),
		e.nueva(t, e.sofiID, "rechazada", "No encaja"),
	}
	ajena := e.nueva(t, e.adminID, "fallida", detalle)
	accion := func(id int64) string { return fmt.Sprintf(`action="/solicitudes/%d/reintentar"`, id) }

	p := e.lista(t, e.sofi)
	if !strings.Contains(p, accion(fall)) || !strings.Contains(p, `method="post"`) || !strings.Contains(p, "Reintentar") {
		t.Errorf("la fallida propia no tiene el formulario con botón Reintentar")
	}
	for _, id := range append(otros, ajena) {
		if strings.Contains(p, accion(id)) {
			t.Errorf("la solicitud %d no debía tener formulario de reintento", id)
		}
	}
	if strings.Contains(p, detalle) {
		t.Errorf("la cuenta sin administrar ve el detalle técnico")
	}

	// Con administrar: botón solo en su propia fallida y detalle visible.
	pa := e.lista(t, e.admin)
	if !strings.Contains(pa, accion(ajena)) {
		t.Errorf("el admin no ve el botón en su fallida propia")
	}
	if strings.Contains(pa, accion(fall)) {
		t.Errorf("el admin ve el botón en una fallida ajena")
	}
	if !strings.Contains(pa, detalle) {
		t.Errorf("el admin no ve el detalle técnico de su fallida")
	}
}
