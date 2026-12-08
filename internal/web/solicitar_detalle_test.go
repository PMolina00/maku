package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
)

// Un fallo de TMDB distinto de 404 da 502 con un aviso claro, no un 500 genérico ni un 404.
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
	if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "TMDB no responde ahora mismo") {
		t.Errorf("estado %d, quería 502 con el aviso", w.Code)
	}
}
