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

// registroP56 records the sign-up POSTs received by a fake Radarr or Sonarr.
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
		t.Fatalf("login of %s: %d -> %q", usuario, est, loc)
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
		t.Fatalf("no active request for %s %d: %v", kind, tmdb, err)
	}
	return s
}

func datosSolP56(kind string, id int64) url.Values {
	return url.Values{"kind": {kind}, "tmdb_id": {strconv.FormatInt(id, 10)}}
}

// Requests flow over HTTP with fake TMDB, Radarr and Sonarr.
func TestAceptacionRecorrido(t *testing.T) {
	e := montarP56(t)

	// sofi requests a movie; it stays pending and Radarr receives nothing.
	if est, _ := e.postP56(t, e.sofi, "/solicitar", datosSolP56("movie", tmdbPeliP56)); est != http.StatusSeeOther {
		t.Fatalf("sofi requests: %d, want 303", est)
	}
	sol := e.solicitud(t, "movie", tmdbPeliP56)
	if sol.Estado != "pendiente" {
		t.Fatalf("state %q, want pending", sol.Estado)
	}
	if n := len(e.radarr.todos()); n != 0 {
		t.Fatalf("Radarr received %d sign-ups, want 0", n)
	}

	// admin approves; Radarr receives 1 sign-up with the TMDB id and the request becomes sent.
	if est, _ := e.postP56(t, e.admin, "/admin/solicitudes/"+strconv.FormatInt(sol.ID, 10)+"/aprobar", url.Values{}); est != http.StatusSeeOther {
		t.Fatalf("approve: %d, want 303", est)
	}
	altas := e.radarr.todos()
	if len(altas) != 1 {
		t.Fatalf("Radarr received %d sign-ups, want 1", len(altas))
	}
	if id, _ := altas[0]["tmdbId"].(float64); int64(id) != tmdbPeliP56 {
		t.Fatalf("tmdbId %v, want %d", altas[0]["tmdbId"], tmdbPeliP56)
	}
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "enviada" {
		t.Fatalf("state %q, want sent", got.Estado)
	}

	// admin requests a series and Sonarr receives it immediately with the TVDB id.
	// A series without seasons now gives 400, so season=1 is sent.
	serie := datosSolP56("show", tmdbSerieP56)
	serie.Set("temporada", "1")
	if est, _ := e.postP56(t, e.admin, "/solicitar", serie); est != http.StatusSeeOther {
		t.Fatalf("admin requests series: %d, want 303", est)
	}
	altasS := e.sonarr.todos()
	if len(altasS) != 1 {
		t.Fatalf("Sonarr received %d sign-ups, want 1", len(altasS))
	}
	if id, _ := altasS[0]["tvdbId"].(float64); int64(id) != tvdbSerieP56 {
		t.Fatalf("tvdbId %v, want %d", altasS[0]["tvdbId"], tvdbSerieP56)
	}

	// requesting the same movie again answers 409 and does not create another request.
	antes, _ := e.st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
	if est, _ := e.postP56(t, e.sofi, "/solicitar", datosSolP56("movie", tmdbPeliP56)); est != http.StatusConflict {
		t.Fatalf("duplicate: %d, want 409", est)
	}
	despues, _ := e.st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
	if len(despues) != len(antes) {
		t.Fatalf("the duplicate created requests: %d before, %d after", len(antes), len(despues))
	}

	// with the title signed up, MarcarDisponibles makes it available and sofi sees it linked.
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
		t.Fatalf("MarcarDisponibles: %v", err)
	}
	if got, _, _ := e.st.SolicitudPorID(sol.ID); got.Estado != "disponible" {
		t.Fatalf("state %q, want available", got.Estado)
	}
	est, _, pagina := (&entornoZ01a{srv: e.srv}).getZ01a(t, e.sofi, "/solicitudes")
	if est != http.StatusOK || !strings.Contains(pagina, "/title/"+strconv.FormatInt(tit, 10)) {
		t.Fatalf("sofi's /solicitudes: %d without link to /title/%d", est, tit)
	}
}
