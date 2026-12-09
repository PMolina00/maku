package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
)

// With q, a disabled (503) or failing (502) TMDB gives the page with a clear notice, not a generic 500.
func TestSolicitarGETErroresDeTMDB(t *testing.T) {
	roto := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	defer roto.Close()
	casos := map[string]struct {
		tmdb   *meta.Cliente
		codigo int
		aviso  string
	}{
		"nil":   {nil, http.StatusServiceUnavailable, "the TMDB key (tmdb.api_key) is not configured"},
		"falla": {&meta.Cliente{Base: roto.URL, BaseImg: roto.URL, Clave: "K", Idioma: "es-MX", HTTP: roto.Client()}, http.StatusBadGateway, "TMDB is not responding right now"},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			d := Deps{TMDB: c.tmdb, Solicitudes: solicitud.Nuevo(nil, nil, nil, nil)}
			for _, u := range []string{"/solicitar?q=matrix", "/solicitar?q=matrix&parcial=1"} {
				w := httptest.NewRecorder()
				solicitarGET(d)(w, httptest.NewRequest("GET", u, nil))
				if w.Code != c.codigo || !strings.Contains(w.Body.String(), c.aviso) {
					t.Errorf("%s: status %d, want %d with %q", u, w.Code, c.codigo, c.aviso)
				}
			}
		})
	}
}
