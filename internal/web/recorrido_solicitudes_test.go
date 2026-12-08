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

// altasRS registra los POST de alta que recibe un Radarr o Sonarr falso.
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

// falsoArrRS levanta un Radarr/Sonarr falso: perfiles, raíces, altas y el lookup indicado.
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

	// CA-1: sofi solicita una película; queda pendiente y Radarr no recibe nada.
	datos := url.Values{"kind": {"movie"}, "tmdb_id": {strconv.Itoa(tmdbPeliRS)}}
	if est, loc, _ := e.postZ01a(t, sofi, "/solicitar", datos); est != http.StatusSeeOther {
		t.Fatalf("sofi solicita: %d -> %q, se esperaba 303", est, loc)
	}
	sol, ok, err := st.SolicitudActiva("movie", tmdbPeliRS)
	if err != nil || !ok {
		t.Fatalf("no hay solicitud activa: %v", err)
	}
	if sol.Estado != "pendiente" {
		t.Fatalf("estado %q, se esperaba pendiente", sol.Estado)
	}
	if n := len(radarr.todas()); n != 0 {
		t.Fatalf("Radarr recibió %d altas antes de aprobar, se esperaban 0", n)
	}

	// CA-2: admin aprueba; Radarr recibe 1 alta con el id de TMDB y la solicitud queda enviada.
	if est, loc, _ := e.postZ01a(t, admin, "/admin/solicitudes/"+strconv.FormatInt(sol.ID, 10)+"/aprobar", url.Values{}); est != http.StatusSeeOther {
		t.Fatalf("aprobar: %d -> %q, se esperaba 303", est, loc)
	}
	altas := radarr.todas()
	if len(altas) != 1 {
		t.Fatalf("Radarr recibió %d altas, se esperaba 1", len(altas))
	}
	if id, _ := altas[0]["tmdbId"].(float64); int64(id) != tmdbPeliRS {
		t.Fatalf("tmdbId %v, se esperaba %d", altas[0]["tmdbId"], tmdbPeliRS)
	}
	if got, _, _ := st.SolicitudPorID(sol.ID); got.Estado != "enviada" {
		t.Fatalf("estado %q, se esperaba enviada", got.Estado)
	}

	// CA-3: admin solicita una serie y Sonarr la recibe en esa misma petición con el id de TVDB.
	// Una serie sin temporadas ahora da 400, así que se envía temporada=1.
	datosSerie := url.Values{"kind": {"show"}, "tmdb_id": {strconv.Itoa(tmdbSerieRS)}, "temporada": {"1"}}
	if est, loc, _ := e.postZ01a(t, admin, "/solicitar", datosSerie); est != http.StatusSeeOther {
		t.Fatalf("admin solicita serie: %d -> %q, se esperaba 303", est, loc)
	}
	altasS := sonarr.todas()
	if len(altasS) != 1 {
		t.Fatalf("Sonarr recibió %d altas, se esperaba 1", len(altasS))
	}
	if id, _ := altasS[0]["tvdbId"].(float64); int64(id) != tvdbSerieRS {
		t.Fatalf("tvdbId %v, se esperaba %d", altasS[0]["tvdbId"], tvdbSerieRS)
	}

	// CA-4: pedir otra vez la película responde 409 y no crea otra solicitud.
	contar := func() int {
		l, err := st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
		if err != nil {
			t.Fatal(err)
		}
		return len(l)
	}
	antes := contar()
	if est, _, _ := e.postZ01a(t, sofi, "/solicitar", datos); est != http.StatusConflict {
		t.Fatalf("duplicado: %d, se esperaba 409", est)
	}
	if n := contar(); n != antes {
		t.Fatalf("el duplicado creó solicitudes: %d antes, %d después", antes, n)
	}

	// CA-5: con el título dado de alta, MarcarDisponibles la pasa a disponible y sofi la ve enlazada.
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
		t.Fatalf("estado %q, se esperaba disponible", got.Estado)
	}
	est, _, pagina := e.getZ01a(t, sofi, "/solicitudes")
	if enlace := "/title/" + strconv.FormatInt(tit, 10); est != http.StatusOK || !strings.Contains(pagina, enlace) {
		t.Fatalf("/solicitudes de sofi: %d sin enlace %s", est, enlace)
	}
}
