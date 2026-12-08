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

// aceptTendenciasCliente monta un TMDB falso que responde en /3/trending/all/week con h.
func aceptTendenciasCliente(t *testing.T, h http.HandlerFunc) *Cliente {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/3/trending/all/week", h)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
}

// CA-1: ruta pedida, language del cliente, descarte de personas y mapeo de campos.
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
		t.Fatalf("resultados = %+v", rs)
	}
	for i := range want {
		if rs[i] != want[i] {
			t.Errorf("rs[%d] = %+v, quiero %+v", i, rs[i], want[i])
		}
	}
}

// CA-1: tope de 20 resultados.
func TestAceptTendenciasTope(t *testing.T) {
	c := aceptTendenciasCliente(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"results":[`+strings.TrimSuffix(strings.Repeat(`{"media_type":"movie","id":1},`, 25), ",")+`]}`)
	})
	rs, err := c.Tendencias(context.Background())
	if err != nil || len(rs) != 20 {
		t.Fatalf("len = %d, err = %v", len(rs), err)
	}
}

// CA-1: reintento ante 429 y error sin la clave de API.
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
		t.Errorf("429 y 200: err = %v, peticiones = %d", err, n.Load())
	}
	c = aceptTendenciasCliente(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	_, err := c.Tendencias(context.Background())
	if err == nil || strings.Contains(err.Error(), clave) {
		t.Errorf("error = %v", err)
	}
}
