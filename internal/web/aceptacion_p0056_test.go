package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	tmdbPeliP56  = 603
	tmdbSerieP56 = 1399
	tvdbSerieP56 = 81189
)

// registroP56 anota los POST de alta que recibe un Radarr o Sonarr falso.
type registroP56 struct {
	mu      sync.Mutex
	cuerpos []map[string]any
}

func (r *registroP56) anotar(b []byte) {
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	r.mu.Lock()
	r.cuerpos = append(r.cuerpos, m)
	r.mu.Unlock()
}

func (r *registroP56) todos() []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]map[string]any(nil), r.cuerpos...)
}

func escribirJSONP56(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

type entornoP56 struct {
	srv         *httptest.Server
	st          *store.Store
	svc         *solicitud.Servicio
	radarr      *registroP56
	sonarr      *registroP56
	sofi, admin *http.Client
}

func montarP56(t *testing.T) *entornoP56 {
	t.Helper()
	e := &entornoP56{radarr: &registroP56{}, sonarr: &registroP56{}}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "p56.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	e.st = st

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/"+strconv.Itoa(tmdbInexistenteP56)):
			http.NotFound(w, r)
		case strings.Contains(r.URL.Path, "/"+strconv.Itoa(tmdbCaidoP56)):
			http.Error(w, "x", http.StatusInternalServerError)
		case strings.HasSuffix(r.URL.Path, "/external_ids"):
			escribirJSONP56(w, map[string]any{"imdb_id": "tt0133093", "tvdb_id": tvdbSerieP56})
		case strings.HasPrefix(r.URL.Path, "/3/tv/"):
			escribirJSONP56(w, map[string]any{"id": tmdbSerieP56, "name": "Serie Falsa", "original_name": "Serie Falsa", "overview": "x", "first_air_date": "2011-04-17",
				"seasons": []map[string]any{{"season_number": 0}, {"season_number": 1}, {"season_number": 2}, {"season_number": 3}}})
		default:
			escribirJSONP56(w, map[string]any{"id": tmdbPeliP56, "title": "Matrix Nueva", "original_title": "Matrix Nueva", "overview": "x", "release_date": "1999-03-30"})
		}
	}))
	t.Cleanup(tmdb.Close)

	comun := func(reg *registroP56, w http.ResponseWriter, r *http.Request) bool {
		switch {
		case r.URL.Path == "/api/v3/qualityprofile":
			escribirJSONP56(w, []map[string]any{{"id": 1, "name": "HD"}})
		case r.URL.Path == "/api/v3/rootfolder":
			escribirJSONP56(w, []map[string]any{{"path": "/media"}})
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			reg.anotar(b)
			escribirJSONP56(w, map[string]any{"id": 1})
		default:
			return false
		}
		return true
	}
	rad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if comun(e.radarr, w, r) {
			return
		}
		escribirJSONP56(w, map[string]any{"tmdbId": tmdbPeliP56, "title": "Matrix Nueva"})
	}))
	t.Cleanup(rad.Close)
	son := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if comun(e.sonarr, w, r) {
			return
		}
		escribirJSONP56(w, []map[string]any{{"tvdbId": tvdbSerieP56, "title": "Serie Falsa", "seasons": []any{}}})
	}))
	t.Cleanup(son.Close)

	cli := &meta.Cliente{Base: tmdb.URL, BaseImg: tmdb.URL, Clave: "K", Idioma: "es-MX", HTTP: tmdb.Client()}
	e.svc = solicitud.Nuevo(st, cli, arr.NuevoRadarr(rad.URL, "k", "", ""), arr.NuevoSonarr(son.URL, "k", "", ""))

	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, TMDB: cli, Solicitudes: e.svc,
	}))
	t.Cleanup(e.srv.Close)
	e.admin, e.sofi = e.entrarP56(t, "admin"), e.entrarP56(t, "sofi")
	return e
}

func (e *entornoP56) entrarP56(t *testing.T, usuario string) *http.Client {
	t.Helper()
	cli := clienteZ01a(t)
	z := &entornoZ01a{srv: e.srv}
	est, loc, _ := z.postZ01a(t, cli, "/login", url.Values{"usuario": {usuario}, "clave": {"secreto"}})
	if est != http.StatusSeeOther {
		t.Fatalf("login de %s: %d -> %q", usuario, est, loc)
	}
	return cli
}

func (e *entornoP56) postP56(t *testing.T, cli *http.Client, ruta string, datos url.Values) (int, string) {
	t.Helper()
	z := &entornoZ01a{srv: e.srv}
	est, _, cuerpo := z.postZ01a(t, cli, ruta, datos)
	return est, cuerpo
}

func (e *entornoP56) solicitud(t *testing.T, kind string, tmdb int64) store.Solicitud {
	t.Helper()
	s, ok, err := e.st.SolicitudActiva(kind, tmdb)
	if err != nil || !ok {
		t.Fatalf("no hay solicitud activa de %s %d: %v", kind, tmdb, err)
	}
	return s
}

func datosSolP56(kind string, id int64) url.Values {
	return url.Values{"kind": {kind}, "tmdb_id": {strconv.FormatInt(id, 10)}}
}

// CA-1, CA-2, CA-3 y CA-4: recorrido de solicitudes por HTTP con TMDB, Radarr y Sonarr falsos.
func TestAceptacionP56Recorrido(t *testing.T) {
	e := montarP56(t)

	// CA-1: sofi solicita una película; queda pendiente y Radarr no recibe nada.
	if est, _ := e.postP56(t, e.sofi, "/solicitar", datosSolP56("movie", tmdbPeliP56)); est != http.StatusSeeOther {
		t.Fatalf("CA-1: sofi solicita: %d, se esperaba 303", est)
	}
	sol := e.solicitud(t, "movie", tmdbPeliP56)
	if sol.Estado != "pendiente" {
		t.Fatalf("CA-1: estado %q, se esperaba pendiente", sol.Estado)
	}
	if n := len(e.radarr.todos()); n != 0 {
		t.Fatalf("CA-1: Radarr recibió %d altas, se esperaban 0", n)
	}

	// CA-2: admin aprueba; Radarr recibe 1 alta con el id de TMDB y la solicitud queda enviada.
	if est, _ := e.postP56(t, e.admin, "/admin/solicitudes/"+strconv.FormatInt(sol.ID, 10)+"/aprobar", url.Values{}); est != http.StatusSeeOther {
		t.Fatalf("CA-2: aprobar: %d, se esperaba 303", est)
	}
	altas := e.radarr.todos()
	if len(altas) != 1 {
		t.Fatalf("CA-2: Radarr recibió %d altas, se esperaba 1", len(altas))
	}
	if id, _ := altas[0]["tmdbId"].(float64); int64(id) != tmdbPeliP56 {
		t.Fatalf("CA-2: tmdbId %v, se esperaba %d", altas[0]["tmdbId"], tmdbPeliP56)
	}
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "enviada" {
		t.Fatalf("CA-2: estado %q, se esperaba enviada", got.Estado)
	}

	// CA-3: admin solicita una serie y Sonarr la recibe al instante con el id de TVDB.
	// Una serie sin temporadas ahora da 400, así que se envía temporada=1.
	serie := datosSolP56("show", tmdbSerieP56)
	serie.Set("temporada", "1")
	if est, _ := e.postP56(t, e.admin, "/solicitar", serie); est != http.StatusSeeOther {
		t.Fatalf("CA-3: admin solicita serie: %d, se esperaba 303", est)
	}
	altasS := e.sonarr.todos()
	if len(altasS) != 1 {
		t.Fatalf("CA-3: Sonarr recibió %d altas, se esperaba 1", len(altasS))
	}
	if id, _ := altasS[0]["tvdbId"].(float64); int64(id) != tvdbSerieP56 {
		t.Fatalf("CA-3: tvdbId %v, se esperaba %d", altasS[0]["tvdbId"], tvdbSerieP56)
	}

	// CA-3: pedir otra vez la misma película responde 409 y no crea otra solicitud.
	antes, _ := e.st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
	if est, _ := e.postP56(t, e.sofi, "/solicitar", datosSolP56("movie", tmdbPeliP56)); est != http.StatusConflict {
		t.Fatalf("CA-3: duplicado: %d, se esperaba 409", est)
	}
	despues, _ := e.st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
	if len(despues) != len(antes) {
		t.Fatalf("CA-3: el duplicado creó solicitudes: %d antes, %d después", len(antes), len(despues))
	}

	// CA-4: con el título dado de alta, MarcarDisponibles la pasa a disponible y sofi la ve enlazada.
	lib, err := e.st.InsertarLibrary(store.Library{Kind: "movie", Root: "/p56"})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := e.st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Matrix Nueva", Year: 1999})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.GuardarMeta(store.Meta{TitleID: tit, TmdbID: tmdbPeliP56, Titulo: "Matrix Nueva"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.MarcarDisponibles(context.Background()); err != nil {
		t.Fatalf("CA-4: MarcarDisponibles: %v", err)
	}
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "disponible" {
		t.Fatalf("CA-4: estado %q, se esperaba disponible", got.Estado)
	}
	est, _, pagina := (&entornoZ01a{srv: e.srv}).getZ01a(t, e.sofi, "/solicitudes")
	if est != http.StatusOK || !strings.Contains(pagina, "/title/"+strconv.FormatInt(tit, 10)) {
		t.Fatalf("CA-4: /solicitudes de sofi: %d sin enlace a /title/%d", est, tit)
	}
}
