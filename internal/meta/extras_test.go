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

// falsoExtras imita a TMDB con credits y temporadas, y cuenta las peticiones por ruta.
func falsoExtras(t *testing.T) (*Cliente, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	mux := http.NewServeMux()
	json := func(w http.ResponseWriter, s string) { io.WriteString(w, s) }
	mux.HandleFunc("/3/search/tv", func(w http.ResponseWriter, r *http.Request) { json(w, `{"results":[{"id":20,"name":"Serie X"}]}`) })
	mux.HandleFunc("/3/search/movie", func(w http.ResponseWriter, r *http.Request) { json(w, `{"results":[{"id":10,"title":"Heat"}]}`) })
	mux.HandleFunc("/3/tv/20", func(w http.ResponseWriter, r *http.Request) {
		json(w, `{"name":"Serie X","overview":"ok","first_air_date":"2010-01-01","poster_path":"","backdrop_path":""}`)
	})
	mux.HandleFunc("/3/movie/10", func(w http.ResponseWriter, r *http.Request) {
		json(w, `{"title":"Heat","overview":"ok","release_date":"1995-12-15","poster_path":"","backdrop_path":""}`)
	})
	mux.HandleFunc("/3/movie/10/credits", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		var b strings.Builder
		b.WriteString(`{"cast":[`)
		for i := 0; i < 12; i++ {
			if i > 0 {
				b.WriteString(",")
			}
			b.WriteString(`{"name":"Actor` + string(rune('A'+i)) + `","character":"Papel"}`)
		}
		b.WriteString(`]}`)
		json(w, b.String())
	})
	mux.HandleFunc("/3/tv/20/aggregate_credits", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		json(w, `{"cast":[{"name":"Ana","roles":[{"character":"Eva"}]}]}`)
	})
	mux.HandleFunc("/3/tv/20/season/1", func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		json(w, `{"episodes":[{"episode_number":1,"name":"Piloto","overview":"Empieza todo.","air_date":"2010-01-01","runtime":45,"still_path":"/s1.jpg"},
			{"episode_number":2,"name":"Dos","overview":"Sigue.","air_date":"2010-01-08","runtime":44,"still_path":""}]}`)
	})
	mux.HandleFunc("/w300/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "STILL") })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Cliente{Base: srv.URL, BaseImg: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}, &n
}

func TestEpisodiosYReparto(t *testing.T) {
	c, n := falsoExtras(t)
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	lib, _ := st.InsertarLibrary(store.Library{Kind: "show", Root: "/r"})
	peli, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Heat", Year: 1995})
	serie, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie X"})
	temp, _ := st.InsertarSeason(store.Season{TitleID: serie, Number: 1})
	st.InsertarEpisode(store.Episode{SeasonID: temp, Number: 1})
	st.InsertarEpisode(store.Episode{SeasonID: temp, Number: 2})
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	Identificar(context.Background(), st, c, dir, log)

	if b, err := os.ReadFile(filepath.Join(dir, "2", "ep", "1x1.jpg")); err != nil || string(b) != "STILL" {
		t.Fatalf("miniatura: %q %v", b, err)
	}
	eps, _ := st.EpisodiosMeta(serie)
	e1, e2 := eps[store.ClaveEp{Temporada: 1, Numero: 1}], eps[store.ClaveEp{Temporada: 1, Numero: 2}]
	if e1.Titulo != "Piloto" || e1.Descripcion != "Empieza todo." || e1.Fecha != "2010-01-01" || e1.Minutos != 45 || !e1.Miniatura || e2.Miniatura || e2.Titulo != "Dos" {
		t.Fatalf("episodios: %+v %+v", e1, e2)
	}
	m, _ := st.LeerMeta(peli)
	if len(m.Reparto) != 8 || m.Reparto[0].Nombre != "ActorA" || m.Reparto[0].Personaje != "Papel" {
		t.Fatalf("reparto de película: %+v", m.Reparto)
	}
	if m, _ := st.LeerMeta(serie); len(m.Reparto) != 1 || m.Reparto[0].Personaje != "Eva" {
		t.Fatalf("reparto de serie: %+v", m.Reparto)
	}
	if r, _ := st.ResumenMeta(); r.SeriesTotal != 1 || r.SeriesCompletas != 1 {
		t.Fatalf("resumen: %+v", r)
	}
	if n.Load() != 3 { // película: credits; serie: credits + 1 temporada
		t.Fatalf("peticiones = %d, quería 3", n.Load())
	}

	// Segunda pasada: nada nuevo que pedir.
	Identificar(context.Background(), st, c, dir, log)
	if n.Load() != 3 {
		t.Fatalf("repitió peticiones: %d", n.Load())
	}
	// Episodio nuevo: se pide otra vez la temporada, sin repetir el reparto.
	st.InsertarEpisode(store.Episode{SeasonID: temp, Number: 3})
	Complementar(context.Background(), st, c, dir, log)
	if n.Load() != 4 {
		t.Fatalf("episodio nuevo: peticiones = %d, quería 4", n.Load())
	}
	// El episodio 3 no existe en TMDB: no se reintenta hasta pasados 7 días.
	Complementar(context.Background(), st, c, dir, log)
	if p, _ := st.TemporadasPendientes(serie, time.Now()); len(p) != 0 || n.Load() != 4 {
		t.Fatalf("reintento anticipado: %v %d", p, n.Load())
	}
}
