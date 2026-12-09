package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
)

// A TMDB failure other than 404 gives 502 with a clear notice, not a generic 500 or a 404.
func TestSolicitarDetalleGETFalloDeTMDB(t *testing.T) {
	roto := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "x", http.StatusInternalServerError)
	}))
	defer roto.Close()
	d := Deps{
		TMDB:        &meta.Cliente{Base: roto.URL, BaseImg: roto.URL, Clave: "K", Idioma: "es-MX", HTTP: roto.Client()},
		Solicitudes: solicitud.Nuevo(nil, nil, nil, nil),
	}
	req := httptest.NewRequest("GET", "/solicitar/movie/603", nil)
	req.SetPathValue("kind", "movie")
	req.SetPathValue("tmdbID", "603")
	w := httptest.NewRecorder()
	solicitarDetalleGET(d)(w, req)
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "TMDB is not responding right now") {
		t.Errorf("status %d, want 502 with the notice", w.Code)
	}
}
