package meta

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

const clave = "CLAVE-SECRETA"

// falso imita a TMDB con JSON fijo.
func falso(t *testing.T) (*httptest.Server, *Cliente) {
	t.Helper()
	mux := http.NewServeMux()
	json := func(w http.ResponseWriter, s string) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, s)
	}
	mux.HandleFunc("/3/search/movie", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		switch {
		case q.Get("query") == "Heat" && q.Get("year") == "1995":
			json(w, `{"results":[{"id":9,"title":"Otra"},{"id":10,"title":"Heat"}]}`)
		case q.Get("query") == "Sin Anio" && q.Get("year") == "":
			json(w, `{"results":[{"id":11,"title":"Primero"}]}`)
		default:
			json(w, `{"results":[]}`)
		}
	})
	mux.HandleFunc("/3/search/tv", func(w http.ResponseWriter, r *http.Request) {
		json(w, `{"results":[{"id":20,"name":"Serie X"}]}`)
	})
	mux.HandleFunc("/3/movie/10", func(w http.ResponseWriter, r *http.Request) {
		ov := ""
		if r.URL.Query().Get("language") == "en-US" {
			ov = "english overview"
		}
		json(w, `{"title":"Fuego","original_title":"Heat","overview":"`+ov+`","genres":[{"name":"Accion"},{"name":"Crimen"}],
			"vote_average":8.2,"release_date":"1995-12-15","runtime":170,"poster_path":"/p.jpg","backdrop_path":"/b.jpg"}`)
	})
	mux.HandleFunc("/3/tv/20", func(w http.ResponseWriter, r *http.Request) {
		json(w, `{"name":"Serie X","original_name":"Series X","overview":"ok","genres":[],"vote_average":7,
			"first_air_date":"2010-01-01","episode_run_time":[45,50],"poster_path":"/sp.jpg","backdrop_path":""}`)
	})
	mux.HandleFunc("/3/movie/401", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 401) })
	mux.HandleFunc("/3/movie/500", func(w http.ResponseWriter, r *http.Request) { http.Error(w, "no", 500) })
	mux.HandleFunc("/w342/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "POSTER") })
	mux.HandleFunc("/w780/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "FONDO") })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv, &Cliente{Base: srv.URL, BaseImg: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
}

func TestBuscarYDetalle(t *testing.T) {
	_, c := falso(t)
	ctx := context.Background()
	if id, err := c.Buscar(ctx, "movie", "Heat", 1995); err != nil || id != 10 {
		t.Fatalf("elección del coincidente: %d %v", id, err)
	}
	if id, err := c.Buscar(ctx, "movie", "Sin Anio", 2000); err != nil || id != 11 {
		t.Fatalf("respaldo sin año: %d %v", id, err)
	}
	if _, err := c.Buscar(ctx, "movie", "Nada", 0); err != ErrNoEncontrado {
		t.Fatalf("esperaba ErrNoEncontrado: %v", err)
	}
	m, err := c.Detalle(ctx, "movie", 10)
	if err != nil || m.Titulo != "Fuego" || m.Original != "Heat" || m.Descripcion != "english overview" ||
		m.Generos != "Accion, Crimen" || m.Nota != 8.2 || m.Anio != 1995 || m.Minutos != 170 || m.PosterPath != "/p.jpg" {
		t.Fatalf("detalle de película: %+v %v", m, err)
	}
	if m, err := c.Detalle(ctx, "show", 20); err != nil || m.Minutos != 45 || m.Anio != 2010 {
		t.Fatalf("detalle de serie: %+v %v", m, err)
	}
}

func TestReintento429(t *testing.T) {
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			return
		}
		io.WriteString(w, `{"results":[{"id":1,"title":"X"}]}`)
	}))
	defer srv.Close()
	c := &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
	ini := time.Now()
	if id, err := c.Buscar(context.Background(), "movie", "X", 0); err != nil || id != 1 {
		t.Fatalf("%d %v", id, err)
	}
	if n.Load() != 2 || time.Since(ini) < 900*time.Millisecond {
		t.Fatalf("no respetó Retry-After: %d peticiones en %v", n.Load(), time.Since(ini))
	}
}

func TestClaveNoApareceEnErrores(t *testing.T) {
	srv, c := falso(t)
	for _, id := range []int64{401, 500} {
		_, err := c.Detalle(context.Background(), "movie", id)
		if err == nil || strings.Contains(err.Error(), clave) {
			t.Fatalf("error = %v", err)
		}
	}
	srv.Close() // error de red: net/http incluiría la URL con la clave
	_, err := c.Detalle(context.Background(), "movie", 10)
	if err == nil || strings.Contains(err.Error(), clave) {
		t.Fatalf("error de red = %v", err)
	}
}

func TestIdentificar(t *testing.T) {
	_, c := falso(t)
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/r"})
	peli, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Heat", Year: 1995})
	serie, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie X"})
	nada, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Inexistente", Year: 2001})
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	Identificar(context.Background(), st, c, dir, log)

	if b, err := os.ReadFile(filepath.Join(dir, "1", "poster.jpg")); err != nil || string(b) != "POSTER" {
		t.Fatalf("póster de la película: %q %v", b, err)
	}
	if _, err := os.ReadFile(filepath.Join(dir, "1", "fondo.jpg")); err != nil {
		t.Fatalf("fondo: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "2", "poster.jpg")); err != nil {
		t.Fatalf("póster de la serie: %v", err)
	}
	for id, est := range map[int64]int{peli: store.MetaIdentificado, serie: store.MetaIdentificado, nada: store.MetaNoEncontrado} {
		if m, _ := st.LeerMeta(id); m.Estado != est {
			t.Errorf("título %d estado %d, quería %d", id, m.Estado, est)
		}
	}
	if p, _ := st.TitulosPendientes(time.Now()); len(p) != 0 {
		t.Fatalf("quedan pendientes: %+v", p)
	}
}
