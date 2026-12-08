package meta

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// multi monta un TMDB falso que responde a /3/search/multi con h.
func multi(t *testing.T, h http.HandlerFunc) *Cliente {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/3/search/multi", h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
}

func TestBuscarTodoMapea(t *testing.T) {
	var query string
	c := multi(t, func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query().Get("query")
		fmt.Fprint(w, `{"results":[
			{"media_type":"movie","id":1,"title":"Peli","original_title":"Film","overview":"s1","release_date":"2020-05-01","poster_path":"/p.jpg"},
			{"media_type":"person","id":2,"name":"Alguien"},
			{"media_type":"tv","id":3,"name":"Serie","original_name":"Show","overview":"s3","first_air_date":"","poster_path":null},
			{"media_type":"tv","id":4,"name":"Otra","first_air_date":"2018-01-01"}]}`)
	})
	rs, err := c.BuscarTodo(context.Background(), "x")
	if err != nil {
		t.Fatal(err)
	}
	if query != "x" {
		t.Errorf("query = %q", query)
	}
	want := []Resultado{
		{Kind: "movie", ID: 1, Titulo: "Peli", Original: "Film", Anio: 2020, Sinopsis: "s1", Poster: "/p.jpg"},
		{Kind: "show", ID: 3, Titulo: "Serie", Original: "Show", Sinopsis: "s3"},
		{Kind: "show", ID: 4, Titulo: "Otra", Anio: 2018},
	}
	if len(rs) != len(want) {
		t.Fatalf("resultados = %+v", rs)
	}
	for i := range want {
		if rs[i] != want[i] {
			t.Errorf("rs[%d] = %+v, quiero %+v", i, rs[i], want[i])
		}
	}
}

func TestBuscarTodoTope(t *testing.T) {
	c := multi(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[`+strings.TrimSuffix(strings.Repeat(`{"media_type":"movie","id":1},`, 25), ",")+`]}`)
	})
	rs, err := c.BuscarTodo(context.Background(), "x")
	if err != nil || len(rs) != 20 {
		t.Fatalf("len = %d, err = %v", len(rs), err)
	}
}

func TestBuscarTodoErrores(t *testing.T) {
	var n atomic.Int32
	c := multi(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"results":[]}`)
	})
	if _, err := c.BuscarTodo(context.Background(), "x"); err != nil || n.Load() != 2 {
		t.Errorf("429 y 200: err = %v, peticiones = %d", err, n.Load())
	}
	c = multi(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	_, err := c.BuscarTodo(context.Background(), "x")
	if err == nil || strings.Contains(err.Error(), clave) {
		t.Errorf("error = %v", err)
	}
}

// externosFalso monta un TMDB falso con las rutas /external_ids de (movie, 603) y (show, 1399).
func externosFalso(t *testing.T, h http.HandlerFunc) (*Cliente, *[]string) {
	t.Helper()
	var rutas []string
	mux := http.NewServeMux()
	for _, p := range []string{"/3/movie/603/external_ids", "/3/tv/1399/external_ids"} {
		mux.HandleFunc(p, func(w http.ResponseWriter, r *http.Request) {
			rutas = append(rutas, r.URL.Path)
			h(w, r)
		})
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}, &rutas
}

func TestIDsExternosRutas(t *testing.T) {
	c, rutas := externosFalso(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"imdb_id":"tt0133093","tvdb_id":121361}`)
	})
	for _, k := range []struct {
		kind string
		id   int64
		ruta string
	}{{"movie", 603, "/3/movie/603/external_ids"}, {"show", 1399, "/3/tv/1399/external_ids"}} {
		imdb, tvdb, err := c.IDsExternos(context.Background(), k.kind, k.id)
		if err != nil || imdb != "tt0133093" || tvdb != 121361 {
			t.Errorf("%s: (%q, %d, %v)", k.kind, imdb, tvdb, err)
		}
		if got := (*rutas)[len(*rutas)-1]; got != k.ruta {
			t.Errorf("ruta = %q, quiero %q", got, k.ruta)
		}
	}
}

func TestIDsExternosVacios(t *testing.T) {
	for _, cuerpo := range []string{`{}`, `{"imdb_id":null,"tvdb_id":null}`} {
		c, _ := externosFalso(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, cuerpo) })
		imdb, tvdb, err := c.IDsExternos(context.Background(), "movie", 603)
		if imdb != "" || tvdb != 0 || err != nil {
			t.Errorf("%s: (%q, %d, %v)", cuerpo, imdb, tvdb, err)
		}
	}
}

func TestIDsExternosKindInvalido(t *testing.T) {
	c, rutas := externosFalso(t, func(w http.ResponseWriter, r *http.Request) {})
	if _, _, err := c.IDsExternos(context.Background(), "persona", 1); err == nil || len(*rutas) != 0 {
		t.Errorf("err = %v, peticiones = %d", err, len(*rutas))
	}
}

func TestIDsExternosErrores(t *testing.T) {
	var n atomic.Int32
	c, _ := externosFalso(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{}`)
	})
	if _, _, err := c.IDsExternos(context.Background(), "movie", 603); err != nil || n.Load() != 2 {
		t.Errorf("429 y 200: err = %v, peticiones = %d", err, n.Load())
	}
	c, _ = externosFalso(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	_, _, err := c.IDsExternos(context.Background(), "movie", 603)
	if err == nil || strings.Contains(err.Error(), clave) {
		t.Errorf("error = %v", err)
	}
}
