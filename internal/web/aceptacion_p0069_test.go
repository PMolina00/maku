package web

import (
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	claveTMDBP69   = "CLAVE-TMDB-P69-ZZ"
	claveRadarrP69 = "CLAVE-RADARR-P69-ZZ"
	claveSonarrP69 = "CLAVE-SONARR-P69-ZZ"
	avisoP69       = "For now, Radarr and Sonarr settings are changed in the configuration file (radarr.* and sonarr.* keys)."
	notaP69        = "Requests are disabled: TMDB is required."
)

type entornoConexionesP69 struct {
	srv *httptest.Server
	a   *auth.Auth
	st  *store.Store
	ck  *http.Cookie // admin account
}

// montarP69 starts the router with the given dependencies (Store is filled in here).
func montarP69(t *testing.T, tmdb *meta.Cliente, radarr, sonarr solicitud.Agregador, conSolicitudes bool) entornoConexionesP69 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p69.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, err := a.NuevaSesion()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{dir}, ClaveHMAC: claveTest,
		TMDB:  tmdb,
		Admin: &AdminDeps{EstadoEscaneo: func() scan.Estado { return scan.Estado{} }, DirCache: dir, DirDatos: dir}}
	if conSolicitudes {
		d.Solicitudes = solicitud.Nuevo(st, nil, radarr, sonarr)
	}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)
	return entornoConexionesP69{srv, a, st, &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}}
}

var etiquetasP69 = regexp.MustCompile(`<[^>]*>`)

// textoP69 returns the HTML without tags, with entities resolved and whitespace collapsed.
func textoP69(cuerpo string) string {
	t := html.UnescapeString(etiquetasP69.ReplaceAllString(cuerpo, " "))
	return strings.Join(strings.Fields(t), " ")
}

// bloqueP69 returns the text from the heading up to the next heading (or the final notice).
func bloqueP69(t *testing.T, texto, titulo, siguiente string) string {
	t.Helper()
	i := strings.Index(texto, titulo+" Status")
	if i < 0 {
		t.Fatalf("no block %q with a Status row in: %s", titulo, texto)
	}
	resto := texto[i:]
	if j := strings.Index(resto[len(titulo):], siguiente); j >= 0 {
		resto = resto[:len(titulo)+j]
	}
	return resto
}

func arrFalsoP69(version string, estado int) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if estado != 200 {
			http.Error(w, "down", estado)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"version":%q}`, version)
	}))
	return s
}

func tmdbFalsoP69(estado int) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if estado != 200 {
			http.Error(w, "down", estado)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"images":{}}`)
	}))
}

func clienteTMDBP69(base string) *meta.Cliente {
	c := meta.Nuevo(claveTMDBP69, "es-ES")
	c.Base, c.Intervalo = base, 0
	return c
}

// Admin gets 200 with the admin layout, three blocks with their rows and the notice; without administrar, 403.
func TestAceptacionPagina(t *testing.T) {
	e := montarP69(t, nil, nil, nil, false)
	r, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	if !strings.Contains(cuerpo, `href="/admin" class="on"`) {
		t.Error("does not use the Administration layout with the admin section active")
	}
	texto := textoP69(cuerpo)
	for _, titulo := range []string{"TMDB", "Radarr", "Sonarr"} {
		b := bloqueP69(t, texto, titulo, map[string]string{"TMDB": "Radarr", "Radarr": "Sonarr", "Sonarr": "For now"}[titulo])
		for _, fila := range []string{"Status", "URL", "Version", "Last error"} {
			if !strings.Contains(b, fila) {
				t.Errorf("block %s without row %q: %s", titulo, fila, b)
			}
		}
		if !regexp.MustCompile(`Status (Connected|Not configured|Error)`).MatchString(b) {
			t.Errorf("block %s with invalid Status: %s", titulo, b)
		}
	}
	if !strings.Contains(texto, avisoP69) { // notice
		t.Errorf("missing the exact configuration notice")
	}
	if japones.MatchString(cuerpo) {
		t.Error("the HTML contains Japanese characters")
	}

	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	id, err := e.st.CrearCuenta(store.Cuenta{Usuario: "luis69", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.a.NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	r, cuerpo = pedir(t, e.srv.URL+"/admin/conexiones", &http.Cookie{Name: cookieSesion, Value: tok}, "")
	if r.StatusCode != http.StatusForbidden || !strings.Contains(cuerpo, "mk-error") {
		t.Errorf("without administrar: status %d, want 403 with the error page", r.StatusCode)
	}
}

// TMDB not configured / configured (connected or error) and requests disabled.
func TestAceptacionTMDBySolicitudesDesactivadas(t *testing.T) {
	// Without TMDB or requests.
	e := montarP69(t, nil, nil, nil, false)
	_, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	texto := textoP69(cuerpo)
	if b := bloqueP69(t, texto, "TMDB", "Radarr"); !strings.Contains(b, "Status Not configured") {
		t.Errorf("TMDB not configured: %s", b)
	}
	for _, c := range [][2]string{{"Radarr", "Sonarr"}, {"Sonarr", "For now"}} {
		if b := bloqueP69(t, texto, c[0], c[1]); !strings.Contains(b, "Status Not configured") {
			t.Errorf("%s with requests disabled: %s", c[0], b)
		}
	}
	if !strings.Contains(texto, notaP69) {
		t.Errorf("missing the note %q", notaP69)
	}

	// TMDB configured: connected or with an error.
	for _, c := range []struct {
		nombre string
		estado int
		quiero string
	}{{"conectado", 200, "Connected"}, {"error", 500, "Error"}} {
		t.Run(c.nombre, func(t *testing.T) {
			fake := tmdbFalsoP69(c.estado)
			defer fake.Close()
			e := montarP69(t, clienteTMDBP69(fake.URL), nil, nil, false)
			r, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
			if r.StatusCode != 200 {
				t.Fatalf("status %d", r.StatusCode)
			}
			b := bloqueP69(t, textoP69(cuerpo), "TMDB", "Radarr")
			for _, s := range []string{"Status " + c.quiero, "URL " + fake.URL, "Version API v3"} {
				if !strings.Contains(b, s) {
					t.Errorf("TMDB block without %q: %s", s, b)
				}
			}
		})
	}
}

// Radarr fine (5.2.6) and Sonarr with 500; the page answers 200 quickly, without keys.
func TestAceptacionSonarrCaidoSinClaves(t *testing.T) {
	radarr, sonarr := arrFalsoP69("5.2.6", 200), arrFalsoP69("", 500)
	defer radarr.Close()
	defer sonarr.Close()
	tmdb := tmdbFalsoP69(200)
	defer tmdb.Close()
	e := montarP69(t, clienteTMDBP69(tmdb.URL), arr.NuevoRadarr(radarr.URL, claveRadarrP69, "", "/m"), arr.NuevoSonarr(sonarr.URL, claveSonarrP69, "", "/s"), true)

	ini := time.Now()
	r, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	if d := time.Since(ini); d >= 5*time.Second {
		t.Errorf("the page took %v", d)
	}
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	texto := textoP69(cuerpo)
	rb := bloqueP69(t, texto, "Radarr", "Sonarr")
	for _, s := range []string{"Status Connected", "URL " + radarr.URL, "Version 5.2.6"} {
		if !strings.Contains(rb, s) {
			t.Errorf("Radarr block without %q: %s", s, rb)
		}
	}
	sb := bloqueP69(t, texto, "Sonarr", "For now")
	if !strings.Contains(sb, "Status Error") || !strings.Contains(sb, "URL "+sonarr.URL) {
		t.Errorf("Sonarr block: %s", sb)
	}
	if i := strings.Index(sb, "Last error"); i < 0 || strings.TrimSpace(strings.TrimPrefix(sb[i:], "Last error")) == "—" || strings.TrimSpace(strings.TrimPrefix(sb[i:], "Last error")) == "" {
		t.Errorf("Sonarr without a reason in Last error: %s", sb)
	}
	for _, s := range []string{claveTMDBP69, claveRadarrP69, claveSonarrP69, "api_key", "apikey"} {
		if strings.Contains(strings.ToLower(cuerpo), strings.ToLower(s)) {
			t.Errorf("the HTML contains %q", s)
		}
	}
}

// With Radarr fine and two failed movie requests, "Last error" shows the most recent one.
func TestAceptacionUltimoErrorDeSolicitudFallida(t *testing.T) {
	radarr := arrFalsoP69("5.2.6", 200)
	defer radarr.Close()
	tmdb := tmdbFalsoP69(200)
	defer tmdb.Close()
	e := montarP69(t, clienteTMDBP69(tmdb.URL), arr.NuevoRadarr(radarr.URL, claveRadarrP69, "", "/m"), nil, true)

	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	cuenta, err := e.st.CrearCuenta(store.Cuenta{Usuario: "ana69", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i, motivo := range []string{"motivo-antiguo-p69", "motivo-reciente-p69"} {
		id, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "movie", TMDBID: int64(100 + i), Titulo: fmt.Sprintf("Peli %d", i), Estado: "pendiente"})
		if err != nil {
			t.Fatal(err)
		}
		if err := e.st.CambiarEstadoSolicitud(id, "fallida", motivo); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			time.Sleep(1100 * time.Millisecond) // dates are stored in seconds
		}
	}

	_, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	texto := textoP69(cuerpo)
	rb := bloqueP69(t, texto, "Radarr", "Sonarr")
	if !strings.Contains(rb, "Status Connected") || !strings.Contains(rb, "motivo-reciente-p69") {
		t.Errorf("Radarr does not show the most recent reason: %s", rb)
	}
	if strings.Contains(texto, "motivo-antiguo-p69") {
		t.Error("shows the reason of the oldest request")
	}
	// Sonarr with no destination or series requests: it does not inherit Radarr's error.
	if sb := bloqueP69(t, texto, "Sonarr", "For now"); strings.Contains(sb, "motivo-") {
		t.Errorf("Sonarr shows a movie error: %s", sb)
	}
}
