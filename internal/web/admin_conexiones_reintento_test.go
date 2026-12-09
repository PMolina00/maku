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
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	claveRadarrAccZ01b   = "clave-radarr-acc-z01b-9f3a"
	claveSonarrAccZ01b   = "clave-sonarr-acc-z01b-7c1d"
	versionRadarrAccZ01b = "5.14.0.9383"
	tmdbPeliAccZ01b      = 603
)

// montarAccZ01b starts the product with a switchable fake Radarr and a fake Sonarr that answers 500.
func montarAccZ01b(t *testing.T) (*entornoZ01a, *atomic.Bool) {
	t.Helper()
	arriba := &atomic.Bool{}
	arriba.Store(true)
	rad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !arriba.Load() {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		switch {
		case r.URL.Path == "/api/v3/system/status":
			jsonRS(w, map[string]any{"version": versionRadarrAccZ01b})
		case r.URL.Path == "/api/v3/qualityprofile":
			jsonRS(w, []map[string]any{{"id": 1, "name": "HD"}})
		case r.URL.Path == "/api/v3/rootfolder":
			jsonRS(w, []map[string]any{{"path": "/media"}})
		case r.Method == http.MethodPost:
			_, _ = io.Copy(io.Discard, r.Body)
			jsonRS(w, map[string]any{"id": 1})
		default:
			jsonRS(w, map[string]any{"tmdbId": tmdbPeliAccZ01b, "title": "Matrix Nueva"})
		}
	}))
	t.Cleanup(rad.Close)
	son := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	t.Cleanup(son.Close)
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		jsonRS(w, map[string]any{"id": tmdbPeliAccZ01b, "title": "Matrix Nueva", "original_title": "Matrix Nueva", "overview": "x", "release_date": "1999-03-30"})
	}))
	t.Cleanup(tmdb.Close)

	st, err := store.Abrir(filepath.Join(t.TempDir(), "acc.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	cli := &meta.Cliente{Base: tmdb.URL, BaseImg: tmdb.URL, Clave: "K", Idioma: "es-MX", HTTP: tmdb.Client()}
	svc := solicitud.Nuevo(st, cli, arr.NuevoRadarr(rad.URL, claveRadarrAccZ01b, "", ""), arr.NuevoSonarr(son.URL, claveSonarrAccZ01b, "", ""))
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, TMDB: cli, Solicitudes: svc,
	}))
	t.Cleanup(srv.Close)
	return &entornoZ01a{srv: srv, st: st}, arriba
}

func esperarAccZ01b(t *testing.T, e *entornoZ01a, cli *http.Client, ruta string, esperado int) string {
	t.Helper()
	est, loc, cuerpo := e.getZ01a(t, cli, ruta)
	if est != esperado {
		t.Fatalf("GET %s: %d -> %q, want %d", ruta, est, loc, esperado)
	}
	return cuerpo
}

func altaAccZ01b(t *testing.T, e *entornoZ01a, admin *http.Client, usuario, clave string, solicitar bool) {
	t.Helper()
	d := url.Values{"usuario": {usuario}, "clave": {clave}, "rol": {"usuario"}}
	if solicitar {
		d.Set("solicitar", "1")
	}
	if est, loc, _ := e.postZ01a(t, admin, "/admin/usuarios", d); est != http.StatusSeeOther {
		t.Fatalf("sign-up of %s: %d -> %q, want 303", usuario, est, loc)
	}
}

// TestAceptacionAdminConexionesYReintento covers the user menu, admin sections, connections and retry flow.
func TestAceptacionAdminConexionesYReintento(t *testing.T) {
	e, radarrArriba := montarAccZ01b(t)
	admin := clienteZ01a(t)
	e.entrarZ01a(t, admin, "admin", "secreto")

	// User menu.
	menu := esperarAccZ01b(t, e, admin, "/admin", http.StatusOK)
	for _, txt := range []string{"Switch profile", "My account", "Sign out"} {
		if !strings.Contains(menu, txt) {
			t.Errorf("the user menu does not contain %q", txt)
		}
	}

	// Four sections, only its own marked as active.
	secciones := []string{"/admin", "/admin/solicitudes", "/admin/usuarios", "/admin/conexiones"}
	for _, ruta := range secciones {
		cuerpo := esperarAccZ01b(t, e, admin, ruta, http.StatusOK)
		i := strings.Index(cuerpo, "mk-admin-secciones")
		if i < 0 {
			t.Fatalf("%s does not show the sections bar", ruta)
		}
		nav := cuerpo[i:]
		if j := strings.Index(nav, "</nav>"); j >= 0 {
			nav = nav[:j]
		}
		if n := strings.Count(nav, "aria-current"); n != 1 {
			t.Errorf("%s marks %d active sections, want 1", ruta, n)
		}
		if !regexp.MustCompile(`<a href="` + regexp.QuoteMeta(ruta) + `"[^>]*aria-current`).MatchString(nav) {
			t.Errorf("%s does not mark its own link as active", ruta)
		}
	}

	// New user, sign-up of beto and beto's login; without a session it redirects to /login.
	if lista := esperarAccZ01b(t, e, admin, "/admin/usuarios", http.StatusOK); !strings.Contains(lista, "New user") {
		t.Error("/admin/usuarios does not offer the new-user link")
	}
	esperarAccZ01b(t, e, admin, "/admin/usuarios/nuevo", http.StatusOK)
	altaAccZ01b(t, e, admin, "beto", "beto1234", false)
	beto := clienteZ01a(t)
	e.entrarZ01a(t, beto, "beto", "beto1234")
	anon := clienteZ01a(t)
	if est, loc, _ := e.getZ01a(t, anon, "/admin/usuarios/nuevo"); est < 300 || est > 399 || loc != "/login" {
		t.Errorf("without a session GET /admin/usuarios/nuevo: %d -> %q, want 3xx to /login", est, loc)
	}

	// Connections with Radarr up and Sonarr returning 500.
	con := esperarAccZ01b(t, e, admin, "/admin/conexiones", http.StatusOK)
	for _, txt := range []string{"Radarr", "Connected", versionRadarrAccZ01b, "Sonarr", "Error"} {
		if !strings.Contains(con, txt) {
			t.Errorf("/admin/conexiones does not contain %q", txt)
		}
	}
	for _, clave := range []string{claveRadarrAccZ01b, claveSonarrAccZ01b} {
		if strings.Contains(con, clave) {
			t.Errorf("/admin/conexiones exposes the key %q", clave)
		}
	}

	// sofi requests with Radarr down; on approval it becomes failed.
	altaAccZ01b(t, e, admin, "sofi", "sofi1234", true)
	sofi := clienteZ01a(t)
	e.entrarZ01a(t, sofi, "sofi", "sofi1234")
	if est, loc, _ := e.postZ01a(t, sofi, "/solicitar", url.Values{"kind": {"movie"}, "tmdb_id": {strconv.Itoa(tmdbPeliAccZ01b)}}); est != http.StatusSeeOther {
		t.Fatalf("sofi requests: %d -> %q, want 303", est, loc)
	}
	sol, ok, err := e.st.SolicitudActiva("movie", tmdbPeliAccZ01b)
	if err != nil || !ok {
		t.Fatalf("no active request: %v", err)
	}
	id := strconv.FormatInt(sol.ID, 10)
	radarrArriba.Store(false)
	e.postZ01a(t, admin, "/admin/solicitudes/"+id+"/aprobar", url.Values{})
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "fallida" {
		t.Fatalf("state %q with Radarr down, want failed", got.Estado)
	}

	// Administration offers the retry.
	if adm := esperarAccZ01b(t, e, admin, "/admin/solicitudes", http.StatusOK); !strings.Contains(adm, "Retry sending") {
		t.Error("/admin/solicitudes does not show the retry action on the failed request")
	}

	// beto gets 403; sofi retries with Radarr up and it becomes Sent.
	if est, loc, _ := e.postZ01a(t, beto, "/solicitudes/"+id+"/reintentar", url.Values{}); est != http.StatusForbidden {
		t.Errorf("beto retries: %d -> %q, want 403", est, loc)
	}
	radarrArriba.Store(true)
	if est, loc, _ := e.postZ01a(t, sofi, "/solicitudes/"+id+"/reintentar", url.Values{}); est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Fatalf("sofi retries: %d -> %q, want 303 to /solicitudes", est, loc)
	}
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "enviada" {
		t.Errorf("state %q after the retry, want sent", got.Estado)
	}
	if pag := esperarAccZ01b(t, e, sofi, "/solicitudes", http.StatusOK); !strings.Contains(pag, "Sent") {
		t.Error("sofi's /solicitudes does not show the sent status")
	}
}
