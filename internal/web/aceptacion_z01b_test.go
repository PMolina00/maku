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

// montarAccZ01b levanta el producto con Radarr falso (conmutable) y Sonarr falso que responde 500.
func montarAccZ01b(t *testing.T) (*entornoZ01a, *atomic.Bool) {
	t.Helper()
	arriba := &atomic.Bool{}
	arriba.Store(true)
	rad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !arriba.Load() {
			http.Error(w, "caído", http.StatusServiceUnavailable)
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
		t.Fatalf("GET %s: %d -> %q, se esperaba %d", ruta, est, loc, esperado)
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
		t.Fatalf("alta de %s: %d -> %q, se esperaba 303", usuario, est, loc)
	}
}

// TestAceptacionZ01b cubre CA-1 a CA-4 del pedido P-0083 (CA-5 es sobre el diff).
func TestAceptacionZ01b(t *testing.T) {
	e, radarrArriba := montarAccZ01b(t)
	admin := clienteZ01a(t)
	e.entrarZ01a(t, admin, "admin", "secreto")

	// CA-1: menú de usuario.
	menu := esperarAccZ01b(t, e, admin, "/admin", http.StatusOK)
	for _, txt := range []string{"Cambiar perfil", "Mi cuenta", "Salir"} {
		if !strings.Contains(menu, txt) {
			t.Errorf("CA-1: el menú de usuario no contiene %q", txt)
		}
	}

	// CA-1: cuatro secciones, solo la propia marcada como activa.
	secciones := []string{"/admin", "/admin/solicitudes", "/admin/usuarios", "/admin/conexiones"}
	for _, ruta := range secciones {
		cuerpo := esperarAccZ01b(t, e, admin, ruta, http.StatusOK)
		i := strings.Index(cuerpo, "mk-admin-secciones")
		if i < 0 {
			t.Fatalf("CA-1: %s no muestra la barra de secciones", ruta)
		}
		nav := cuerpo[i:]
		if j := strings.Index(nav, "</nav>"); j >= 0 {
			nav = nav[:j]
		}
		if n := strings.Count(nav, "aria-current"); n != 1 {
			t.Errorf("CA-1: %s marca %d secciones activas, se esperaba 1", ruta, n)
		}
		if !regexp.MustCompile(`<a href="` + regexp.QuoteMeta(ruta) + `"[^>]*aria-current`).MatchString(nav) {
			t.Errorf("CA-1: %s no marca su propio enlace como activo", ruta)
		}
	}

	// CA-1: Nuevo usuario, alta de beto y entrada de beto; sin sesión redirige a /login.
	if lista := esperarAccZ01b(t, e, admin, "/admin/usuarios", http.StatusOK); !strings.Contains(lista, "Nuevo usuario") {
		t.Error("CA-1: /admin/usuarios no ofrece \"Nuevo usuario\"")
	}
	esperarAccZ01b(t, e, admin, "/admin/usuarios/nuevo", http.StatusOK)
	altaAccZ01b(t, e, admin, "beto", "beto1234", false)
	beto := clienteZ01a(t)
	e.entrarZ01a(t, beto, "beto", "beto1234")
	anon := clienteZ01a(t)
	if est, loc, _ := e.getZ01a(t, anon, "/admin/usuarios/nuevo"); est < 300 || est > 399 || loc != "/login" {
		t.Errorf("CA-1: sin sesión GET /admin/usuarios/nuevo: %d -> %q, se esperaba 3xx a /login", est, loc)
	}

	// CA-2: conexiones con Radarr arriba y Sonarr en 500.
	con := esperarAccZ01b(t, e, admin, "/admin/conexiones", http.StatusOK)
	for _, txt := range []string{"Radarr", "Conectado", versionRadarrAccZ01b, "Sonarr", "Error"} {
		if !strings.Contains(con, txt) {
			t.Errorf("CA-2: /admin/conexiones no contiene %q", txt)
		}
	}
	for _, clave := range []string{claveRadarrAccZ01b, claveSonarrAccZ01b} {
		if strings.Contains(con, clave) {
			t.Errorf("CA-2: /admin/conexiones expone la clave %q", clave)
		}
	}

	// CA-3: sofi solicita con Radarr caído; al aprobar queda fallida.
	altaAccZ01b(t, e, admin, "sofi", "sofi1234", true)
	sofi := clienteZ01a(t)
	e.entrarZ01a(t, sofi, "sofi", "sofi1234")
	if est, loc, _ := e.postZ01a(t, sofi, "/solicitar", url.Values{"kind": {"movie"}, "tmdb_id": {strconv.Itoa(tmdbPeliAccZ01b)}}); est != http.StatusSeeOther {
		t.Fatalf("sofi solicita: %d -> %q, se esperaba 303", est, loc)
	}
	sol, ok, err := e.st.SolicitudActiva("movie", tmdbPeliAccZ01b)
	if err != nil || !ok {
		t.Fatalf("no hay solicitud activa: %v", err)
	}
	id := strconv.FormatInt(sol.ID, 10)
	radarrArriba.Store(false)
	e.postZ01a(t, admin, "/admin/solicitudes/"+id+"/aprobar", url.Values{})
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "fallida" {
		t.Fatalf("CA-3: estado %q con Radarr caído, se esperaba fallida", got.Estado)
	}

	// CA-4: Administración ofrece el reintento.
	if adm := esperarAccZ01b(t, e, admin, "/admin/solicitudes", http.StatusOK); !strings.Contains(adm, "Reintentar envío") {
		t.Error("CA-4: /admin/solicitudes no muestra \"Reintentar envío\" en la solicitud fallida")
	}

	// CA-3: beto recibe 403; sofi reintenta con Radarr arriba y pasa a Enviada.
	if est, loc, _ := e.postZ01a(t, beto, "/solicitudes/"+id+"/reintentar", url.Values{}); est != http.StatusForbidden {
		t.Errorf("CA-3: beto reintenta: %d -> %q, se esperaba 403", est, loc)
	}
	radarrArriba.Store(true)
	if est, loc, _ := e.postZ01a(t, sofi, "/solicitudes/"+id+"/reintentar", url.Values{}); est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Fatalf("CA-3: sofi reintenta: %d -> %q, se esperaba 303 a /solicitudes", est, loc)
	}
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "enviada" {
		t.Errorf("CA-3: estado %q tras el reintento, se esperaba enviada", got.Estado)
	}
	if pag := esperarAccZ01b(t, e, sofi, "/solicitudes", http.StatusOK); !strings.Contains(pag, "Enviada") {
		t.Error("CA-3: /solicitudes de sofi no muestra \"Enviada\"")
	}
}
