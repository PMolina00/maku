package arr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// servidorRadarr simulates Radarr. It records the POSTs received.
type servidorRadarr struct {
	mu       sync.Mutex
	posts    []map[string]any
	claves   []string
	lookup   func(w http.ResponseWriter)
	postResp func(w http.ResponseWriter)
	status   func(w http.ResponseWriter)
}

func (s *servidorRadarr) nuevo(t *testing.T) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.claves = append(s.claves, r.Header.Get("X-Api-Key"))
		s.mu.Unlock()
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v3/movie/lookup/tmdb":
			if r.URL.Query().Get("tmdbId") != "603" {
				http.Error(w, "tmdbId inesperado", 400)
				return
			}
			if s.lookup != nil {
				s.lookup(w)
				return
			}
			io.WriteString(w, `{"title":"The Matrix","tmdbId":603,"year":1999}`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/qualityprofile":
			io.WriteString(w, `[{"id":4,"name":"Any"},{"id":6,"name":"HD-1080p"}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/rootfolder":
			io.WriteString(w, `[{"path":"/movies"},{"path":"/otras"}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/system/status":
			if s.status != nil {
				s.status(w)
				return
			}
			io.WriteString(w, `{}`)
		case r.Method == "POST" && r.URL.Path == "/api/v3/movie":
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
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func TestAceptacionAgregarFlujoCompleto(t *testing.T) {
	s := &servidorRadarr{}
	srv := s.nuevo(t)
	r := NuevoRadarr(srv.URL, "k", "", "")
	if err := r.Agregar(context.Background(), 603); err != nil {
		t.Fatalf("Agregar: %v", err)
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
	if p["title"] != "The Matrix" || p["tmdbId"] != float64(603) {
		t.Errorf("lookup fields not preserved: %v", p)
	}
	if p["qualityProfileId"] != float64(4) || p["rootFolderPath"] != "/movies" || p["monitored"] != true {
		t.Errorf("wrong added fields: %v", p)
	}
	opts, _ := p["addOptions"].(map[string]any)
	if opts["searchForMovie"] != true {
		t.Errorf("addOptions.searchForMovie: %v", p["addOptions"])
	}
	if r.HTTP.Timeout != 15*time.Second {
		t.Errorf("Timeout = %v", r.HTTP.Timeout)
	}
}

func TestAceptacionPerfilYRaiz(t *testing.T) {
	casos := []struct {
		nombre, perfil, raiz string
		wantPerfil           float64
		wantRaiz             string
		wantErr              string
	}{
		{"empty profile", "", "", 4, "/movies", ""},
		{"case-insensitive profile", "hd-1080p", "", 6, "/movies", ""},
		{"perfil inexistente", "4K", "", 0, "", "4K"},
		{"explicit root", "", "/otras", 4, "/otras", ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := &servidorRadarr{}
			srv := s.nuevo(t)
			err := NuevoRadarr(srv.URL, "k", c.perfil, c.raiz).Agregar(context.Background(), 603)
			if c.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, c.wantErr)
				}
				if len(s.posts) != 0 {
					t.Fatal("no POST must be sent")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(s.posts) != 1 || s.posts[0]["qualityProfileId"] != c.wantPerfil || s.posts[0]["rootFolderPath"] != c.wantRaiz {
				t.Fatalf("POST = %v", s.posts)
			}
		})
	}
}

func TestAceptacionAyudantesEnTipoBase(t *testing.T) {
	s := &servidorRadarr{}
	srv := s.nuevo(t)
	r := NuevoRadarr(srv.URL, "k", "", "")
	// Promoted from the embedded base type.
	id, err := r.resolverPerfil(context.Background(), "any")
	if err != nil || id != 4 {
		t.Fatalf("resolverPerfil = %d, %v", id, err)
	}
	ruta, err := r.resolverRaiz(context.Background(), "")
	if err != nil || ruta != "/movies" {
		t.Fatalf("resolverRaiz = %q, %v", ruta, err)
	}
}

func TestAceptacionYaExisteYNoEncontrado(t *testing.T) {
	casos := []struct {
		nombre   string
		lookup   func(w http.ResponseWriter)
		postResp func(w http.ResponseWriter)
		want     error
		wantPost int
	}{
		{"lookup with id", func(w http.ResponseWriter) { io.WriteString(w, `{"id":12,"title":"X","tmdbId":603}`) }, nil, ErrYaExiste, 0},
		{"POST 400 MovieExistsValidator", nil, func(w http.ResponseWriter) {
			w.WriteHeader(400)
			io.WriteString(w, `[{"errorCode":"MovieExistsValidator","errorMessage":"ya existe"}]`)
		}, ErrYaExiste, 1},
		{"lookup 404", func(w http.ResponseWriter) { w.WriteHeader(404) }, nil, ErrNoEncontrado, 0},
		{"lookup without tmdbId", func(w http.ResponseWriter) { io.WriteString(w, `{"title":"X"}`) }, nil, ErrNoEncontrado, 0},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := &servidorRadarr{lookup: c.lookup, postResp: c.postResp}
			srv := s.nuevo(t)
			err := NuevoRadarr(srv.URL, "k", "", "").Agregar(context.Background(), 603)
			if !errors.Is(err, c.want) {
				t.Fatalf("error = %v, want %v", err, c.want)
			}
			if len(s.posts) != c.wantPost {
				t.Fatalf("POST = %d, want %d", len(s.posts), c.wantPost)
			}
		})
	}
}

func TestAceptacionErrorHTTPSinSecretos(t *testing.T) {
	const clave = "clave-secreta-xyz"
	fallo := func(w http.ResponseWriter) {
		w.WriteHeader(500)
		io.WriteString(w, `{"message":"boom"}`)
	}
	casos := map[string]*servidorRadarr{
		"lookup": {lookup: fallo},
		"post":   {postResp: fallo},
		"status": {status: fallo},
	}
	for nombre, s := range casos {
		t.Run(nombre, func(t *testing.T) {
			srv := s.nuevo(t)
			r := NuevoRadarr(srv.URL, clave, "", "")
			var err error
			if nombre == "status" {
				err = r.Comprobar(context.Background())
			} else {
				err = r.Agregar(context.Background(), 603)
			}
			if err == nil {
				t.Fatal("expected an error")
			}
			m := err.Error()
			if !strings.Contains(m, "500") || !strings.Contains(m, "boom") {
				t.Errorf("missing code or message: %q", m)
			}
			if strings.Contains(m, clave) || strings.Contains(m, srv.URL) {
				t.Errorf("the error exposes key or URL: %q", m)
			}
		})
	}
}

func TestAceptacionComprobar(t *testing.T) {
	s := &servidorRadarr{}
	srv := s.nuevo(t)
	if err := NuevoRadarr(srv.URL, "k", "", "").Comprobar(context.Background()); err != nil {
		t.Fatalf("200: %v", err)
	}
	if len(s.claves) != 1 || s.claves[0] != "k" {
		t.Errorf("X-Api-Key: %v", s.claves)
	}

	s2 := &servidorRadarr{status: func(w http.ResponseWriter) { w.WriteHeader(401) }}
	srv2 := s2.nuevo(t)
	err := NuevoRadarr(srv2.URL, "k", "", "").Comprobar(context.Background())
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("401: %v", err)
	}
}
