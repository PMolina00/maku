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

// aceptTendenciasCliente sets up a fake TMDB that answers /3/trending/all/week with h.
func aceptTendenciasCliente(t *testing.T, h http.HandlerFunc) *Cliente {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/3/trending/all/week", h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
}

// requested path, client language, dropping of people and field mapping.
func TestAceptTendenciasRutaYMapeo(t *testing.T) {
	var idioma string
	c := aceptTendenciasCliente(t, func(w http.ResponseWriter, r *http.Request) {
		idioma = r.URL.Query().Get("language")
		fmt.Fprint(w, `{"results":[
			{"media_type":"movie","id":1,"title":"Peli","original_title":"Film","overview":"s1","release_date":"2020-05-01","poster_path":"/p.jpg"},
			{"media_type":"person","id":2,"name":"Alguien"},
			{"media_type":"tv","id":3,"name":"Serie","original_name":"Show","overview":"s3","first_air_date":"","poster_path":null},
			{"media_type":"tv","id":4,"name":"Otra","first_air_date":"2018-01-01"}]}`)
	})
	rs, err := c.Tendencias(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if idioma != "es-MX" {
		t.Errorf("language = %q", idioma)
	}
	want := []Resultado{
		{Kind: "movie", ID: 1, Titulo: "Peli", Original: "Film", Anio: 2020, Sinopsis: "s1", Poster: "/p.jpg"},
		{Kind: "show", ID: 3, Titulo: "Serie", Original: "Show", Sinopsis: "s3"},
		{Kind: "show", ID: 4, Titulo: "Otra", Anio: 2018},
	}
	if len(rs) != len(want) {
		t.Fatalf("results = %+v", rs)
	}
	for i := range want {
		if rs[i] != want[i] {
			t.Errorf("rs[%d] = %+v, want %+v", i, rs[i], want[i])
		}
	}
}

// cap of 20 results.
func TestAceptTendenciasTope(t *testing.T) {
	c := aceptTendenciasCliente(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[`+strings.TrimSuffix(strings.Repeat(`{"media_type":"movie","id":1},`, 25), ",")+`]}`)
	})
	rs, err := c.Tendencias(context.Background())
	if err != nil || len(rs) != 20 {
		t.Fatalf("len = %d, err = %v", len(rs), err)
	}
}

// retry on 429 and an error without the API key.
func TestAceptTendenciasErrores(t *testing.T) {
	var n atomic.Int32
	c := aceptTendenciasCliente(t, func(w http.ResponseWriter, r *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, `{"results":[]}`)
	})
	if _, err := c.Tendencias(context.Background()); err != nil || n.Load() != 2 {
		t.Errorf("429 and 200: err = %v, requests = %d", err, n.Load())
	}
	c = aceptTendenciasCliente(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	_, err := c.Tendencias(context.Background())
	if err == nil || strings.Contains(err.Error(), clave) {
		t.Errorf("error = %v", err)
	}
}
