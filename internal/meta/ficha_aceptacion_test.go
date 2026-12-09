package meta

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

const claveAcept = "CLAVE-ACEPT"

// servidorAcept imitates TMDB: each path has a function that answers; it records paths and languages.
type servidorAcept struct {
	mu       sync.Mutex
	peticion []string // "ruta?language"
	cliente  *Cliente
}

func (s *servidorAcept) rutas() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.peticion...)
}

func nuevoServidorAcept(t *testing.T, h func(w http.ResponseWriter, r *http.Request)) *servidorAcept {
	t.Helper()
	s := &servidorAcept{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.peticion = append(s.peticion, r.URL.Path+"?"+r.URL.Query().Get("language"))
		s.mu.Unlock()
		h(w, r)
	}))
	t.Cleanup(srv.Close)
	s.cliente = &Cliente{Base: srv.URL, BaseImg: srv.URL, Clave: claveAcept, Idioma: "es-MX", HTTP: srv.Client()}
	return s
}

func jsonAcept(w http.ResponseWriter, s string) {
	w.Header().Set("Content-Type", "application/json")
	io.WriteString(w, s)
}

const peliAcept = `{"title":"El club","original_title":"Fight Club","release_date":"1999-10-15","overview":"%s",
	"genres":[{"name":"Drama"}],"runtime":139,"poster_path":"/p.jpg","backdrop_path":"/b.jpg"}`

func serieAcept(runtime string) string {
	return `{"name":"Juego","original_name":"GoT","first_air_date":"2011-04-17","overview":"ok","genres":[{"name":"Drama"}],
	"episode_run_time":` + runtime + `,"poster_path":"/sp.jpg","backdrop_path":"/sb.jpg",
	"seasons":[{"season_number":2,"name":"T2","episode_count":10,"air_date":"2012-04-01"},
	{"season_number":0,"name":"Especiales","episode_count":3,"air_date":"2010-12-05"},
	{"season_number":1,"name":"T1","episode_count":10,"air_date":"2011-04-17"}]}`
}

// movie record in a single request.
func TestAceptFichaPelicula(t *testing.T) {
	s := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) {
		jsonAcept(w, fmt.Sprintf(peliAcept, "Sinopsis ES"))
	})
	f, err := s.cliente.Ficha(context.Background(), "movie", 550)
	if err != nil {
		t.Fatal(err)
	}
	if f.Kind != "movie" || f.ID != 550 || f.Titulo != "El club" || f.Original != "Fight Club" || f.Anio != 1999 ||
		f.Sinopsis != "Sinopsis ES" || !reflect.DeepEqual(f.Generos, []string{"Drama"}) || f.Minutos != 139 {
		t.Fatalf("record: %+v", f)
	}
	if !strings.HasSuffix(f.Poster, "/p.jpg") || !strings.HasSuffix(f.Fondo, "/b.jpg") {
		t.Fatalf("poster/backdrop: %q %q", f.Poster, f.Fondo)
	}
	if len(f.Temporadas) != 0 {
		t.Fatalf("seasons: %+v", f.Temporadas)
	}
	if got := s.rutas(); len(got) != 1 || !strings.HasPrefix(got[0], "/3/movie/550?") {
		t.Fatalf("requests: %v", got)
	}
}

// series record with sorted seasons and Minutos.
func TestAceptFichaSerie(t *testing.T) {
	for _, c := range []struct {
		runtime string
		minutos int
	}{{"[60,55]", 60}, {"[]", 0}} {
		s := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) { jsonAcept(w, serieAcept(c.runtime)) })
		f, err := s.cliente.Ficha(context.Background(), "show", 1399)
		if err != nil {
			t.Fatal(err)
		}
		want := []TemporadaFicha{{0, "Especiales", 3, 2010}, {1, "T1", 10, 2011}, {2, "T2", 10, 2012}}
		if f.Kind != "show" || f.Anio != 2011 || f.Minutos != c.minutos || !reflect.DeepEqual(f.Temporadas, want) {
			t.Fatalf("record (%s): %+v", c.runtime, f)
		}
		if got := s.rutas(); len(got) != 1 || !strings.HasPrefix(got[0], "/3/tv/1399?") {
			t.Fatalf("requests: %v", got)
		}
	}
}

// an empty synopsis is requested in en-US; with a synopsis the request is not made.
func TestAceptFichaSinopsisEnUS(t *testing.T) {
	s := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) {
		ov := ""
		if r.URL.Query().Get("language") == "en-US" {
			ov = "Plot EN"
		}
		jsonAcept(w, fmt.Sprintf(peliAcept, ov))
	})
	f, err := s.cliente.Ficha(context.Background(), "movie", 550)
	if err != nil || f.Sinopsis != "Plot EN" || f.Titulo != "El club" || f.Minutos != 139 {
		t.Fatalf("record: %+v %v", f, err)
	}
	got := s.rutas()
	if len(got) != 2 || got[1] != "/3/movie/550?en-US" {
		t.Fatalf("requests: %v", got)
	}

	s2 := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) {
		jsonAcept(w, fmt.Sprintf(peliAcept, "Ya hay"))
	})
	if f, err := s2.cliente.Ficha(context.Background(), "movie", 550); err != nil || f.Sinopsis != "Ya hay" {
		t.Fatalf("record: %+v %v", f, err)
	}
	if got := s2.rutas(); len(got) != 1 {
		t.Fatalf("requests: %v", got)
	}
}

// invalid kind without a request; 404 keeps ErrNoEncontrado.
func TestAceptFichaKindY404(t *testing.T) {
	s := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 404) })
	for _, k := range []string{"season", "", "tv"} {
		if _, err := s.cliente.Ficha(context.Background(), k, 1); err == nil {
			t.Fatalf("kind %q without error", k)
		}
	}
	if got := s.rutas(); len(got) != 0 {
		t.Fatalf("requests made with invalid kind: %v", got)
	}
	for _, k := range []string{"movie", "show"} {
		if _, err := s.cliente.Ficha(context.Background(), k, 1); !errors.Is(err, ErrNoEncontrado) {
			t.Fatalf("%s: err = %v", k, err)
		}
	}
}

// retry on 429 and the key does not appear in errors.
func TestAceptFichaReintentoYClave(t *testing.T) {
	var mu sync.Mutex
	n := 0
	s := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		n++
		cur := n
		mu.Unlock()
		if cur == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(429)
			return
		}
		jsonAcept(w, fmt.Sprintf(peliAcept, "ok"))
	})
	f, err := s.cliente.Ficha(context.Background(), "movie", 550)
	if err != nil || f.Titulo != "El club" {
		t.Fatalf("record: %+v %v", f, err)
	}
	if got := s.rutas(); len(got) != 2 {
		t.Fatalf("requests: %v", got)
	}

	e := nuevoServidorAcept(t, func(w http.ResponseWriter, r *http.Request) { http.Error(w, "boom", 500) })
	for _, k := range []string{"movie", "show"} {
		if _, err := e.cliente.Ficha(context.Background(), k, 1); err == nil || strings.Contains(err.Error(), claveAcept) {
			t.Fatalf("%s: error = %v", k, err)
		}
	}
}
