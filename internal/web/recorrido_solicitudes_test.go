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
	tmdbPeliRS  = 603
	tmdbSerieRS = 1399
	tvdbSerieRS = 81189
)

// altasRS records the sign-up POSTs received by a fake Radarr or Sonarr.
type altasRS struct {
	mu      sync.Mutex
	cuerpos []map[string]any
}

func (r *altasRS) anotar(b []byte) {
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	r.mu.Lock()
	r.cuerpos = append(r.cuerpos, m)
	r.mu.Unlock()
}

func (r *altasRS) todas() []map[string]any {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]map[string]any(nil), r.cuerpos...)
}

func jsonRS(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// falsoArrRS starts a fake Radarr/Sonarr: profiles, roots, sign-ups and the given lookup.
func falsoArrRS(t *testing.T, reg *altasRS, lookup any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/v3/qualityprofile":
			jsonRS(w, []map[string]any{{"id": 1, "name": "HD"}})
		case r.URL.Path == "/api/v3/rootfolder":
			jsonRS(w, []map[string]any{{"path": "/media"}})
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			reg.anotar(b)
			jsonRS(w, map[string]any{"id": 1})
		default:
			jsonRS(w, lookup)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRecorridoSolicitudes(t *testing.T) {
	radarr, sonarr := &altasRS{}, &altasRS{}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "rs.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })

	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/external_ids") {
			jsonRS(w, map[string]any{"imdb_id": "tt0133093", "tvdb_id": tvdbSerieRS})
			return
		}
		if strings.HasPrefix(r.URL.Path, "/3/tv/") {
			jsonRS(w, map[string]any{"id": tmdbSerieRS, "name": "Serie Falsa", "original_name": "Serie Falsa", "overview": "x", "first_air_date": "2011-04-17",
				"seasons": []map[string]any{{"season_number": 0}, {"season_number": 1}, {"season_number": 2}, {"season_number": 3}}})
			return
		}
		jsonRS(w, map[string]any{"id": tmdbPeliRS, "title": "Matrix Nueva", "original_title": "Matrix Nueva", "overview": "x", "release_date": "1999-03-30"})
	}))
	t.Cleanup(tmdb.Close)
	rad := falsoArrRS(t, radarr, map[string]any{"tmdbId": tmdbPeliRS, "title": "Matrix Nueva"})
	son := falsoArrRS(t, sonarr, []map[string]any{{"tvdbId": tvdbSerieRS, "title": "Serie Falsa", "seasons": []any{}}})

	cli := &meta.Cliente{Base: tmdb.URL, BaseImg: tmdb.URL, Clave: "K", Idioma: "es-MX", HTTP: tmdb.Client()}
	svc := solicitud.Nuevo(st, cli, arr.NuevoRadarr(rad.URL, "k", "", ""), arr.NuevoSonarr(son.URL, "k", "", ""))

	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, TMDB: cli, Solicitudes: svc,
	}))
	t.Cleanup(srv.Close)

	e := &entornoZ01a{srv: srv, st: st}
	admin, sofi := clienteZ01a(t), clienteZ01a(t)
	e.entrarZ01a(t, admin, "admin", "secreto")
	e.entrarZ01a(t, sofi, "sofi", "secreto")

	// sofi requests a movie; it stays pending and Radarr receives nothing.
	datos := url.Values{"kind": {"movie"}, "tmdb_id": {strconv.Itoa(tmdbPeliRS)}}
	if est, loc, _ := e.postZ01a(t, sofi, "/solicitar", datos); est != http.StatusSeeOther {
		t.Fatalf("sofi requests: %d -> %q, want 303", est, loc)
	}
	sol, ok, err := st.SolicitudActiva("movie", tmdbPeliRS)
	if err != nil || !ok {
		t.Fatalf("no active request: %v", err)
	}
	if sol.Estado != "pendiente" {
		t.Fatalf("state %q, want pending", sol.Estado)
	}
	if n := len(radarr.todas()); n != 0 {
		t.Fatalf("Radarr received %d sign-ups before approving, want 0", n)
	}

	// admin approves; Radarr receives 1 sign-up with the TMDB id and the request becomes sent.
	if est, loc, _ := e.postZ01a(t, admin, "/admin/solicitudes/"+strconv.FormatInt(sol.ID, 10)+"/aprobar", url.Values{}); est != http.StatusSeeOther {
		t.Fatalf("approve: %d -> %q, want 303", est, loc)
	}
	altas := radarr.todas()
	if len(altas) != 1 {
		t.Fatalf("Radarr received %d sign-ups, want 1", len(altas))
	}
	if id, _ := altas[0]["tmdbId"].(float64); int64(id) != tmdbPeliRS {
		t.Fatalf("tmdbId %v, want %d", altas[0]["tmdbId"], tmdbPeliRS)
	}
	if got, _, _ := st.SolicitudPorID(sol.ID); got.Estado != "enviada" {
		t.Fatalf("state %q, want sent", got.Estado)
	}

	// admin requests a series and Sonarr receives it in that same request with the TVDB id.
	// A series without seasons now gives 400, so season=1 is sent.
	datosSerie := url.Values{"kind": {"show"}, "tmdb_id": {strconv.Itoa(tmdbSerieRS)}, "temporada": {"1"}}
	if est, loc, _ := e.postZ01a(t, admin, "/solicitar", datosSerie); est != http.StatusSeeOther {
		t.Fatalf("admin requests series: %d -> %q, want 303", est, loc)
	}
	altasS := sonarr.todas()
	if len(altasS) != 1 {
		t.Fatalf("Sonarr received %d sign-ups, want 1", len(altasS))
	}
	if id, _ := altasS[0]["tvdbId"].(float64); int64(id) != tvdbSerieRS {
		t.Fatalf("tvdbId %v, want %d", altasS[0]["tvdbId"], tvdbSerieRS)
	}

	// requesting the movie again answers 409 and does not create another request.
	contar := func() int {
		l, err := st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	antes := contar()
	if est, _, _ := e.postZ01a(t, sofi, "/solicitar", datos); est != http.StatusConflict {
		t.Fatalf("duplicate: %d, want 409", est)
	}
	if n := contar(); n != antes {
		t.Fatalf("the duplicate created requests: %d before, %d after", antes, n)
	}

	// with the title signed up, MarcarDisponibles makes it available and sofi sees it linked.
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/rs"})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Matrix Nueva", Year: 1999})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: tit, TmdbID: tmdbPeliRS, Titulo: "Matrix Nueva"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.MarcarDisponibles(context.Background()); err != nil {
		t.Fatalf("MarcarDisponibles: %v", err)
	}
	if got, _, _ := st.SolicitudPorID(sol.ID); got.Estado != "disponible" {
		t.Fatalf("state %q, want available", got.Estado)
	}
	est, _, pagina := e.getZ01a(t, sofi, "/solicitudes")
	if enlace := "/title/" + strconv.FormatInt(tit, 10); est != http.StatusOK || !strings.Contains(pagina, enlace) {
		t.Fatalf("sofi's /solicitudes: %d without link %s", est, enlace)
	}
}
