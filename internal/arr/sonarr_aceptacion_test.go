package arr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// servidorSonarr simulates Sonarr v3. It records the POSTs and the lookup queries.
type servidorSonarr struct {
	mu       sync.Mutex
	posts    []map[string]any
	terminos []string
	claves   []string
	lookup   string // lookup JSON body; empty uses the default
	postResp func(w http.ResponseWriter)
	status   int
}

const lookupSonarrPorDefecto = `[
 {"title":"Otra","tvdbId":999,"seasons":[{"seasonNumber":1,"monitored":false}]},
 {"title":"Serie Objetivo","tvdbId":81189,"year":2008,"seriesType":"standard","extra":{"a":1},
  "seasons":[{"seasonNumber":0,"monitored":false},{"seasonNumber":1,"monitored":false},{"seasonNumber":2,"monitored":false}]}
]`

func (s *servidorSonarr) nuevo(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.claves = append(s.claves, r.Header.Get("X-Api-Key"))
		s.mu.Unlock()
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v3/series/lookup":
			s.mu.Lock()
			s.terminos = append(s.terminos, r.URL.Query().Get("term"))
			s.mu.Unlock()
			if s.lookup != "" {
				io.WriteString(w, s.lookup)
				return
			}
			io.WriteString(w, lookupSonarrPorDefecto)
		case r.Method == "GET" && r.URL.Path == "/api/v3/qualityprofile":
			io.WriteString(w, `[{"id":4,"name":"Any"},{"id":6,"name":"HD-1080p"}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/rootfolder":
			io.WriteString(w, `[{"path":"/series"},{"path":"/otras"}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/system/status":
			if s.status != 0 {
				w.WriteHeader(s.status)
			}
			io.WriteString(w, `{}`)
		case r.Method == "POST" && r.URL.Path == "/api/v3/series":
			var m map[string]any
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &m)
			s.mu.Lock()
			s.posts = append(s.posts, m)
			s.mu.Unlock()
			if s.postResp != nil {
				s.postResp(w)
				return
			}
			w.WriteHeader(201)
			io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// lookup by tvdb, picking the right result and a single POST with the expected body.
func TestSonarrAgregarFlujoCompleto(t *testing.T) {
	s := &servidorSonarr{}
	srv := s.nuevo(t)
	if err := NuevoSonarr(srv.URL, "k", "", "").Agregar(context.Background(), 81189); err != nil {
		t.Fatalf("Agregar: %v", err)
	}
	if len(s.terminos) != 1 || s.terminos[0] != "tvdb:81189" {
		t.Fatalf("lookup terms = %v", s.terminos)
	}
	if len(s.posts) != 1 {
		t.Fatalf("expected 1 POST, got %d", len(s.posts))
	}
	for _, k := range s.claves {
		if k != "k" {
			t.Fatalf("X-Api-Key = %q", k)
		}
	}
	p := s.posts[0]
	if p["title"] != "Serie Objetivo" || p["tvdbId"] != float64(81189) || p["seriesType"] != "standard" {
		t.Errorf("lookup fields not preserved: %v", p)
	}
	if extra, _ := p["extra"].(map[string]any); extra["a"] != float64(1) {
		t.Errorf("nested lookup fields not preserved: %v", p["extra"])
	}
	if p["monitored"] != true || p["seasonFolder"] != true {
		t.Errorf("wrong monitored/seasonFolder: %v", p)
	}
	temps, _ := p["seasons"].([]any)
	if len(temps) != 3 {
		t.Fatalf("seasons = %v", p["seasons"])
	}
	for _, e := range temps {
		m, _ := e.(map[string]any)
		if m["monitored"] != true {
			t.Errorf("unmonitored season: %v", m)
		}
	}
	opts, _ := p["addOptions"].(map[string]any)
	if opts["monitor"] != "all" || opts["searchForMissingEpisodes"] != true {
		t.Errorf("addOptions = %v", p["addOptions"])
	}
}

// qualityProfileId and rootFolderPath come from resolverPerfil and resolverRaiz.
func TestSonarrPerfilYRaiz(t *testing.T) {
	casos := []struct {
		nombre, perfil, raiz string
	}{
		{"valores por defecto", "", ""},
		{"perfil por nombre", "hd-1080p", ""},
		{"explicit root", "", "/otras"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := &servidorSonarr{}
			srv := s.nuevo(t)
			cli := NuevoSonarr(srv.URL, "k", c.perfil, c.raiz)
			wantPerfil, err := cli.resolverPerfil(context.Background(), c.perfil)
			if err != nil {
				t.Fatal(err)
			}
			wantRaiz, err := cli.resolverRaiz(context.Background(), c.raiz)
			if err != nil {
				t.Fatal(err)
			}
			if err := cli.Agregar(context.Background(), 81189); err != nil {
				t.Fatal(err)
			}
			if len(s.posts) != 1 {
				t.Fatalf("POST = %d", len(s.posts))
			}
			if s.posts[0]["qualityProfileId"] != float64(wantPerfil) || s.posts[0]["rootFolderPath"] != wantRaiz {
				t.Fatalf("POST = %v, want profile %d and root %q", s.posts[0], wantPerfil, wantRaiz)
			}
		})
	}
}

// series already exists (id > 0 without POST, or 400 SeriesExistsValidator).
func TestSonarrYaExiste(t *testing.T) {
	casos := []struct {
		nombre   string
		lookup   string
		postResp func(w http.ResponseWriter)
		wantPost int
	}{
		{"lookup with id", `[{"id":12,"title":"X","tvdbId":81189,"seasons":[]}]`, nil, 0},
		{"POST 400 SeriesExistsValidator", "", func(w http.ResponseWriter) {
			w.WriteHeader(400)
			io.WriteString(w, `[{"errorCode":"SeriesExistsValidator","errorMessage":"ya existe"}]`)
		}, 1},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := &servidorSonarr{lookup: c.lookup, postResp: c.postResp}
			srv := s.nuevo(t)
			err := NuevoSonarr(srv.URL, "k", "", "").Agregar(context.Background(), 81189)
			if !errors.Is(err, ErrYaExiste) {
				t.Fatalf("error = %v, want ErrYaExiste", err)
			}
			if len(s.posts) != c.wantPost {
				t.Fatalf("POST = %d, want %d", len(s.posts), c.wantPost)
			}
		})
	}
}

// no result for that tvdbId: ErrNoEncontrado and no POST.
func TestSonarrNoEncontrado(t *testing.T) {
	casos := []struct{ nombre, lookup string }{
		{"empty list", `[]`},
		{"tvdbId ausente", `[{"title":"Otra","tvdbId":999,"seasons":[]},{"title":"Sin id","seasons":[]}]`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := &servidorSonarr{lookup: c.lookup}
			srv := s.nuevo(t)
			err := NuevoSonarr(srv.URL, "k", "", "").Agregar(context.Background(), 81189)
			if !errors.Is(err, ErrNoEncontrado) {
				t.Fatalf("error = %v, want ErrNoEncontrado", err)
			}
			if len(s.posts) != 0 {
				t.Fatalf("no POST must be sent, got %d", len(s.posts))
			}
		})
	}
}

// Comprobar calls /api/v3/system/status; nil on 200, error on 401 and 500.
func TestSonarrComprobar(t *testing.T) {
	casos := []struct {
		estado  int
		wantErr bool
	}{{200, false}, {401, true}, {500, true}}
	for _, c := range casos {
		s := &servidorSonarr{status: c.estado}
		srv := s.nuevo(t)
		err := NuevoSonarr(srv.URL, "k", "", "").Comprobar(context.Background())
		if (err != nil) != c.wantErr {
			t.Errorf("status %d: error = %v", c.estado, err)
		}
		if len(s.claves) != 1 || s.claves[0] != "k" {
			t.Errorf("status %d: X-Api-Key = %v", c.estado, s.claves)
		}
	}
}
