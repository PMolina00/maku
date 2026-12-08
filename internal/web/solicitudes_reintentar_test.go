package web

import (
	"context"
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

// Flujo por HTTP: Radarr falla la primera vez; otra cuenta recibe 403 sin llamadas;
// la lista solo muestra el formulario en la fallida; la dueña reintenta y queda enviada.
func TestReintentarFlujoHTTP(t *testing.T) {
	e := montarP64(t, false)
	id := e.nueva(t, e.sofiID, "pendiente", "")
	otra := e.nueva(t, e.sofiID, "pendiente", "")
	_ = e.svc.Aprobar(context.Background(), id)
	if got := e.estado(t, id); got != "fallida" {
		t.Fatalf("estado %q, quería fallida", got)
	}
	if est, _, _ := e.reintentar(t, e.luis, id, ""); est != http.StatusForbidden {
		t.Errorf("otra cuenta: estado %d, quería 403", est)
	}
	if n := atomic.LoadInt32(e.llamada); n != 1 {
		t.Errorf("llamadas tras el 403: %d, quería 1", n)
	}
	p := e.lista(t, e.sofi)
	if !strings.Contains(p, fmt.Sprintf(`action="/solicitudes/%d/reintentar"`, id)) {
		t.Errorf("la fallida no tiene el formulario")
	}
	if strings.Contains(p, fmt.Sprintf(`action="/solicitudes/%d/reintentar"`, otra)) {
		t.Errorf("la pendiente tiene formulario")
	}
	if est, loc, _ := e.reintentar(t, e.sofi, id, ""); est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Errorf("estado %d Location %q, quería 303 y /solicitudes", est, loc)
	}
	if got := e.estado(t, id); got != "enviada" {
		t.Errorf("estado %q, quería enviada", got)
	}
}

type radarrNada struct{}

func (radarrNada) Agregar(context.Context, int64) error { return nil }
func (radarrNada) Comprobar(context.Context) error      { return nil }

// Un id no numérico da 404.
func TestReintentarIDInvalido(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/r.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, Solicitudes: solicitud.Nuevo(st, nil, radarrNada{}, nil)}))
	t.Cleanup(srv.Close)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	l, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"admin"}, "clave": {"secreto"}})
	if err != nil {
		t.Fatal(err)
	}
	l.Body.Close()
	if len(l.Cookies()) != 1 {
		t.Fatalf("login: %d", l.StatusCode)
	}
	req, _ := http.NewRequest("POST", srv.URL+"/solicitudes/abc/reintentar", nil)
	req.Header.Set("Origin", srv.URL)
	req.AddCookie(l.Cookies()[0])
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Errorf("estado %d, quería 404", r.StatusCode)
	}
}
