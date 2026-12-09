package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// seccionActivaZ01b checks that the page's sections bar marks only the route's link.
func seccionActivaZ01b(t *testing.T, cuerpo, ruta string) {
	t.Helper()
	i := strings.Index(cuerpo, "mk-admin-secciones")
	if i < 0 {
		t.Fatalf("%s: no sections bar", ruta)
	}
	nav := cuerpo[i:]
	if j := strings.Index(nav, "</nav>"); j >= 0 {
		nav = nav[:j]
	}
	if n := strings.Count(nav, "aria-current"); n != 1 {
		t.Errorf("%s: %d active sections, want 1", ruta, n)
	}
	if !regexp.MustCompile(`<a href="` + regexp.QuoteMeta(ruta) + `"[^>]*aria-current`).MatchString(nav) {
		t.Errorf("%s: its link has no aria-current", ruta)
	}
}

const (
	claveRadarrZ01b   = "clave-radarr-z01b-4e8a"
	claveSonarrZ01b   = "clave-sonarr-z01b-2b6f"
	versionRadarrZ01b = "5.14.0.9383"
)

// falsoRadarrZ01b answers system/status with a version; arriba=false simulates it being down.
func falsoRadarrZ01b(t *testing.T) (*httptest.Server, *atomic.Bool) {
	t.Helper()
	arriba := &atomic.Bool{}
	arriba.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !arriba.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		jsonRS(w, map[string]any{"version": versionRadarrZ01b})
	}))
	t.Cleanup(srv.Close)
	return srv, arriba
}

// montarConexionesZ01b starts the product with a fake Radarr and a fake Sonarr that answers 500.
func montarConexionesZ01b(t *testing.T) (*entornoZ01a, *atomic.Bool) {
	t.Helper()
	rad, arriba := falsoRadarrZ01b(t)
	son := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(son.Close)
	st, err := store.Abrir(filepath.Join(t.TempDir(), "c.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	svc := solicitud.Nuevo(st, nil, arr.NuevoRadarr(rad.URL, claveRadarrZ01b, "", ""), arr.NuevoSonarr(son.URL, claveSonarrZ01b, "", ""))
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, Solicitudes: svc,
	}))
	t.Cleanup(srv.Close)
	return &entornoZ01a{srv: srv, st: st}, arriba
}

func TestConexionesAdmin(t *testing.T) {
	e, _ := montarConexionesZ01b(t)
	admin := clienteZ01a(t)
	e.entrarZ01a(t, admin, "admin", "secreto")
	est, loc, cuerpo := e.getZ01a(t, admin, "/admin/conexiones")
	if est != http.StatusOK {
		t.Fatalf("GET /admin/conexiones: %d -> %q", est, loc)
	}
	for _, txt := range []string{"Radarr", "Connected", versionRadarrZ01b, "Sonarr", "Error"} {
		if !strings.Contains(cuerpo, txt) {
			t.Errorf("connections without %q", txt)
		}
	}
	for _, clave := range []string{claveRadarrZ01b, claveSonarrZ01b} {
		if strings.Contains(cuerpo, clave) {
			t.Errorf("connections exposes the key %q", clave)
		}
	}
}

// Retries not covered by the acceptance tests: sending fails again, request not failed and nonexistent id.
func TestReintentoLimites(t *testing.T) {
	e, arriba := montarConexionesZ01b(t)
	arriba.Store(false)
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	cuenta, err := e.st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	crear := func(tmdb int64, estado string) string {
		id, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "movie", TMDBID: tmdb, Titulo: "P", Estado: estado})
		if err != nil {
			t.Fatal(err)
		}
		return strconv.FormatInt(id, 10)
	}
	fallida, enviada := crear(1, "fallida"), crear(2, "enviada")
	sofi := clienteZ01a(t)
	e.entrarZ01a(t, sofi, "sofi", "secreto")

	casos := []struct {
		nombre, id string
		esperado   int
	}{
		{"Radarr still down", fallida, http.StatusSeeOther},
		{"no fallida", enviada, http.StatusConflict},
		{"inexistente", "9999", http.StatusNotFound},
	}
	for _, c := range casos {
		if est, loc, _ := e.postZ01a(t, sofi, "/solicitudes/"+c.id+"/reintentar", url.Values{}); est != c.esperado {
			t.Errorf("%s: %d -> %q, want %d", c.nombre, est, loc, c.esperado)
		}
	}
	n, _ := strconv.ParseInt(fallida, 10, 64)
	if got, _, _ := e.st.SolicitudPorID(n); got.Estado != "fallida" {
		t.Errorf("state %q after a failed retry, want failed", got.Estado)
	}
}

func TestRecorridoAdmin(t *testing.T) {
	e := montarZ01a(t)
	admin := clienteZ01a(t)
	e.entrarZ01a(t, admin, "admin", "secreto")

	est, loc, cuerpo := e.getZ01a(t, admin, "/admin")
	if est != http.StatusOK {
		t.Fatalf("GET /admin: %d -> %q", est, loc)
	}
	for _, txt := range []string{"Switch profile", "My account", "Sign out"} {
		if !strings.Contains(cuerpo, txt) {
			t.Errorf("user menu without %q", txt)
		}
	}

	for _, ruta := range []string{"/admin", "/admin/solicitudes", "/admin/usuarios", "/admin/conexiones"} {
		est, loc, cuerpo := e.getZ01a(t, admin, ruta)
		if est != http.StatusOK {
			t.Fatalf("GET %s: %d -> %q, want 200", ruta, est, loc)
		}
		seccionActivaZ01b(t, cuerpo, ruta)
	}

	_, _, lista := e.getZ01a(t, admin, "/admin/usuarios")
	if !strings.Contains(lista, "New user") {
		t.Error("/admin/usuarios without the new-user link")
	}
	if est, loc, _ := e.getZ01a(t, admin, "/admin/usuarios/nuevo"); est != http.StatusOK {
		t.Fatalf("GET /admin/usuarios/nuevo: %d -> %q, want 200", est, loc)
	}
	d := url.Values{"usuario": {"beto"}, "clave": {"beto1234"}, "rol": {"usuario"}}
	if est, loc, _ := e.postZ01a(t, admin, "/admin/usuarios", d); est != http.StatusSeeOther {
		t.Fatalf("sign-up of beto: %d -> %q, want 303", est, loc)
	}
	e.entrarZ01a(t, clienteZ01a(t), "beto", "beto1234")

	est, loc, _ = e.getZ01a(t, clienteZ01a(t), "/admin/usuarios/nuevo")
	if est < 300 || est > 399 || loc != "/login" {
		t.Errorf("without a session GET /admin/usuarios/nuevo: %d -> %q, want 3xx to /login", est, loc)
	}
}
