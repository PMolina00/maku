package web

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// A POST with a missing kind or a non-integer tmdb_id answers 400 without creating requests.
func TestSolicitarPOSTDatosInvalidos(t *testing.T) {
	e := entornoSolicitarP35(t, true)
	casos := []struct {
		nombre string
		datos  url.Values
	}{
		{"sin kind", url.Values{"tmdb_id": {"603"}}},
		{"tmdb_id no entero", url.Values{"kind": {"movie"}, "tmdb_id": {"abc"}}},
		{"sin tmdb_id", url.Values{"kind": {"movie"}}},
		{"tmdb_id cero", url.Values{"kind": {"movie"}, "tmdb_id": {"0"}}},
		{"tmdb_id negativo", url.Values{"kind": {"movie"}, "tmdb_id": {"-5"}}},
		{"kind desconocido", url.Values{"kind": {"book"}, "tmdb_id": {"603"}}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			req, _ := http.NewRequest("POST", e.srv.URL+"/solicitar", strings.NewReader(c.datos.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", e.srv.URL)
			req.AddCookie(e.conPerm)
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			r.Body.Close()
			if r.StatusCode != http.StatusBadRequest {
				t.Errorf("status %d, want 400", r.StatusCode)
			}
		})
	}
}

// tmdbInexistenteP56 is an id to which the fake TMDB answers 404.
const tmdbInexistenteP56 = 999999

// A tmdb_id that TMDB does not have gives 404 with a message, not 500, and creates no requests.
func TestSolicitarPOSTTituloInexistente(t *testing.T) {
	e := montarP56(t)
	for _, datos := range []url.Values{
		{"kind": {"movie"}, "tmdb_id": {strconv.Itoa(tmdbInexistenteP56)}},
		{"kind": {"show"}, "tmdb_id": {strconv.Itoa(tmdbInexistenteP56)}, "temporada": {"1"}},
	} {
		est, cuerpo := e.postP56(t, e.admin, "/solicitar", datos)
		if est != http.StatusNotFound || !strings.Contains(cuerpo, "We couldn&#39;t find that title.") {
			t.Errorf("%s: %d, want 404 with the message", datos.Get("kind"), est)
		}
	}
	if n := totalSolicitudesP79(t, e.st); n != 0 {
		t.Errorf("%d requests were created", n)
	}
}

// tmdbCaidoP56 is an id to which the fake TMDB answers 500 (TMDB down).
const tmdbCaidoP56 = 999998

// With TMDB down, the POST answers 502 with a clear notice (not a generic 500) and creates no requests.
func TestSolicitarPOSTTMDBCaido(t *testing.T) {
	e := montarP56(t)
	for _, datos := range []url.Values{
		{"kind": {"movie"}, "tmdb_id": {strconv.Itoa(tmdbCaidoP56)}},
		{"kind": {"show"}, "tmdb_id": {strconv.Itoa(tmdbCaidoP56)}, "temporada": {"1"}},
	} {
		est, cuerpo := e.postP56(t, e.admin, "/solicitar", datos)
		if est != http.StatusBadGateway || !strings.Contains(cuerpo, "TMDB is not responding right now") {
			t.Errorf("%s: %d, want 502 with the notice", datos.Get("kind"), est)
		}
	}
	if n := totalSolicitudesP79(t, e.st); n != 0 {
		t.Errorf("%d requests were created", n)
	}
}
