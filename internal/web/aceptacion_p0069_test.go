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
	avisoP69       = "La configuración de Radarr y Sonarr se cambia, por ahora, en el archivo de configuración (claves radarr.* y sonarr.*). Más adelante se podrá editar desde aquí."
	notaP69        = "Las solicitudes están desactivadas: hace falta TMDB."
)

type entornoConexionesP69 struct {
	srv *httptest.Server
	a   *auth.Auth
	st  *store.Store
	ck  *http.Cookie // cuenta admin
}

// montarP69 arranca el router con las dependencias dadas (Store se rellena aquí).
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

// textoP69 devuelve el HTML sin etiquetas, con entidades resueltas y espacios colapsados.
func textoP69(cuerpo string) string {
	t := html.UnescapeString(etiquetasP69.ReplaceAllString(cuerpo, " "))
	return strings.Join(strings.Fields(t), " ")
}

// bloqueP69 devuelve el texto desde el título hasta el título siguiente (o hasta el aviso final).
func bloqueP69(t *testing.T, texto, titulo, siguiente string) string {
	t.Helper()
	i := strings.Index(texto, titulo+" Estado")
	if i < 0 {
		t.Fatalf("no hay un bloque %q con fila Estado en: %s", titulo, texto)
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
			http.Error(w, "caído", estado)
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
			http.Error(w, "caído", estado)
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

// CA-1 y CA-5: admin recibe 200 con layout admin, tres bloques con sus filas y el aviso; sin administrar, 403.
func TestAceptacionP69CA1Pagina(t *testing.T) {
	e := montarP69(t, nil, nil, nil, false)
	r, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	if !strings.Contains(cuerpo, `href="/admin" class="on"`) {
		t.Error("no usa el layout de Administración con la sección admin activa")
	}
	texto := textoP69(cuerpo)
	for _, titulo := range []string{"TMDB", "Radarr", "Sonarr"} {
		b := bloqueP69(t, texto, titulo, map[string]string{"TMDB": "Radarr", "Radarr": "Sonarr", "Sonarr": "La configuración"}[titulo])
		for _, fila := range []string{"Estado", "URL", "Versión", "Último error"} {
			if !strings.Contains(b, fila) {
				t.Errorf("bloque %s sin fila %q: %s", titulo, fila, b)
			}
		}
		if !regexp.MustCompile(`Estado (Conectado|Sin configurar|Error)`).MatchString(b) {
			t.Errorf("bloque %s con Estado no válido: %s", titulo, b)
		}
	}
	if !strings.Contains(texto, avisoP69) { // CA-5
		t.Errorf("falta el aviso de configuración exacto")
	}
	if japones.MatchString(cuerpo) {
		t.Error("el HTML contiene caracteres japoneses")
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
		t.Errorf("sin administrar: estado %d, quería 403 con la página de error", r.StatusCode)
	}
}

// CA-2: TMDB sin configurar / configurado (conectado o error) y solicitudes desactivadas.
func TestAceptacionP69CA2TMDBySolicitudesDesactivadas(t *testing.T) {
	// Sin TMDB ni solicitudes.
	e := montarP69(t, nil, nil, nil, false)
	_, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	texto := textoP69(cuerpo)
	if b := bloqueP69(t, texto, "TMDB", "Radarr"); !strings.Contains(b, "Estado Sin configurar") {
		t.Errorf("TMDB sin configurar: %s", b)
	}
	for _, c := range [][2]string{{"Radarr", "Sonarr"}, {"Sonarr", "La configuración"}} {
		if b := bloqueP69(t, texto, c[0], c[1]); !strings.Contains(b, "Estado Sin configurar") {
			t.Errorf("%s con solicitudes desactivadas: %s", c[0], b)
		}
	}
	if !strings.Contains(texto, notaP69) {
		t.Errorf("falta la nota %q", notaP69)
	}

	// TMDB configurado: conectado o con error.
	for _, c := range []struct {
		nombre string
		estado int
		quiero string
	}{{"conectado", 200, "Conectado"}, {"error", 500, "Error"}} {
		t.Run(c.nombre, func(t *testing.T) {
			fake := tmdbFalsoP69(c.estado)
			defer fake.Close()
			e := montarP69(t, clienteTMDBP69(fake.URL), nil, nil, false)
			r, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
			if r.StatusCode != 200 {
				t.Fatalf("estado %d", r.StatusCode)
			}
			b := bloqueP69(t, textoP69(cuerpo), "TMDB", "Radarr")
			for _, s := range []string{"Estado " + c.quiero, "URL " + fake.URL, "Versión API v3"} {
				if !strings.Contains(b, s) {
					t.Errorf("bloque TMDB sin %q: %s", s, b)
				}
			}
		})
	}
}

// CA-3: Radarr bien (5.2.6) y Sonarr con 500; la página responde 200 rápido, sin claves.
func TestAceptacionP69CA3SonarrCaidoSinClaves(t *testing.T) {
	radarr, sonarr := arrFalsoP69("5.2.6", 200), arrFalsoP69("", 500)
	defer radarr.Close()
	defer sonarr.Close()
	tmdb := tmdbFalsoP69(200)
	defer tmdb.Close()
	e := montarP69(t, clienteTMDBP69(tmdb.URL), arr.NuevoRadarr(radarr.URL, claveRadarrP69, "", "/m"), arr.NuevoSonarr(sonarr.URL, claveSonarrP69, "", "/s"), true)

	ini := time.Now()
	r, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	if d := time.Since(ini); d >= 5*time.Second {
		t.Errorf("la página tardó %v", d)
	}
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	texto := textoP69(cuerpo)
	rb := bloqueP69(t, texto, "Radarr", "Sonarr")
	for _, s := range []string{"Estado Conectado", "URL " + radarr.URL, "Versión 5.2.6"} {
		if !strings.Contains(rb, s) {
			t.Errorf("bloque Radarr sin %q: %s", s, rb)
		}
	}
	sb := bloqueP69(t, texto, "Sonarr", "La configuración")
	if !strings.Contains(sb, "Estado Error") || !strings.Contains(sb, "URL "+sonarr.URL) {
		t.Errorf("bloque Sonarr: %s", sb)
	}
	if i := strings.Index(sb, "Último error"); i < 0 || strings.TrimSpace(strings.TrimPrefix(sb[i:], "Último error")) == "—" || strings.TrimSpace(strings.TrimPrefix(sb[i:], "Último error")) == "" {
		t.Errorf("Sonarr sin motivo en Último error: %s", sb)
	}
	for _, s := range []string{claveTMDBP69, claveRadarrP69, claveSonarrP69, "api_key", "apikey"} {
		if strings.Contains(strings.ToLower(cuerpo), strings.ToLower(s)) {
			t.Errorf("el HTML contiene %q", s)
		}
	}
}

// CA-4: con Radarr bien y dos solicitudes de película fallidas, "Último error" muestra la más reciente.
func TestAceptacionP69CA4UltimoErrorDeSolicitudFallida(t *testing.T) {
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
			time.Sleep(1100 * time.Millisecond) // las fechas se guardan en segundos
		}
	}

	_, cuerpo := pedir(t, e.srv.URL+"/admin/conexiones", e.ck, "")
	texto := textoP69(cuerpo)
	rb := bloqueP69(t, texto, "Radarr", "Sonarr")
	if !strings.Contains(rb, "Estado Conectado") || !strings.Contains(rb, "motivo-reciente-p69") {
		t.Errorf("Radarr no muestra el motivo más reciente: %s", rb)
	}
	if strings.Contains(texto, "motivo-antiguo-p69") {
		t.Error("muestra el motivo de la solicitud más antigua")
	}
	// Sonarr sin destino ni solicitudes de serie: no hereda el error de Radarr.
	if sb := bloqueP69(t, texto, "Sonarr", "La configuración"); strings.Contains(sb, "motivo-") {
		t.Errorf("Sonarr muestra un error de película: %s", sb)
	}
}
