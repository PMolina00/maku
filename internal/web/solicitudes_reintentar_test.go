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

// Flow over HTTP: Radarr fails the first time; another account gets 403 with no calls;
// the list shows the form only on the failed request; the owner retries and it becomes sent.
func TestReintentarFlujoHTTP(t *testing.T) {
	e := montarP64(t, false)
	id := e.nueva(t, e.sofiID, "pendiente", "")
	otra := e.nueva(t, e.sofiID, "pendiente", "")
	_ = e.svc.Aprobar(context.Background(), id)
	if got := e.estado(t, id); got != "fallida" {
		t.Fatalf("state %q, want failed", got)
	}
	if est, _, _ := e.reintentar(t, e.luis, id, ""); est != http.StatusForbidden {
		t.Errorf("another account: status %d, want 403", est)
	}
	if n := atomic.LoadInt32(e.llamada); n != 1 {
		t.Errorf("calls after the 403: %d, want 1", n)
	}
	p := e.lista(t, e.sofi)
	if !strings.Contains(p, fmt.Sprintf(`action="/solicitudes/%d/reintentar"`, id)) {
		t.Errorf("the failed request has no form")
	}
	if strings.Contains(p, fmt.Sprintf(`action="/solicitudes/%d/reintentar"`, otra)) {
		t.Errorf("the pending request has a form")
	}
	if est, loc, _ := e.reintentar(t, e.sofi, id, ""); est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Errorf("status %d Location %q, want 303 and /solicitudes", est, loc)
	}
	if got := e.estado(t, id); got != "enviada" {
		t.Errorf("state %q, want sent", got)
	}
}

type radarrNada struct{}

func (radarrNada) Agregar(context.Context, int64) error { return nil }
func (radarrNada) Comprobar(context.Context) error      { return nil }

// A non-numeric id gives 404.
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
		t.Errorf("status %d, want 404", r.StatusCode)
	}
}
