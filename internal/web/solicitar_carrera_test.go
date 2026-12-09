package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// almacenCiego never sees the active request: it reproduces the request that loses the race.
type almacenCiego struct{ *store.Store }

func (almacenCiego) SolicitudActiva(string, int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, nil
}

type catalogoCarrera struct{}

func (catalogoCarrera) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{Titulo: "Matrix Nueva", Anio: 1999}, nil
}

func (catalogoCarrera) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

// Losing the race between the check and the insert answers 409, not 500, and leaves a single request.
func TestSolicitarPerderCarrera409(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/carrera.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), st), Store: st, ClaveHMAC: claveTest,
		Solicitudes: solicitud.Nuevo(almacenCiego{st}, catalogoCarrera{}, agregadorP35{}, nil)}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"ana"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login: %d with %d cookies", r.StatusCode, len(r.Cookies()))
	}
	ck := r.Cookies()[0]

	pedir := func() (int, string, string) {
		req, _ := http.NewRequest("POST", srv.URL+"/solicitar", strings.NewReader("kind=movie&tmdb_id=603"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(ck)
		r, err := cli.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, r.Header.Get("Location"), string(b)
	}

	if estado, loc, _ := pedir(); estado != http.StatusSeeOther || loc != "/solicitudes" {
		t.Fatalf("first: %d to %q, want 303 to /solicitudes", estado, loc)
	}
	estado, _, cuerpo := pedir()
	if estado != http.StatusConflict || !strings.Contains(cuerpo, "That title already has an active request.") {
		t.Fatalf("second: %d %q, want 409 with the notice", estado, cuerpo)
	}
	if sols, err := st.SolicitudesPorEstado("pendiente"); err != nil || len(sols) != 1 {
		t.Fatalf("requests = %d (%v), want 1", len(sols), err)
	}
}
