package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
)

// Con q, un TMDB desactivado (503) o que falla (502) da la página con un aviso claro, no un 500 genérico.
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
		"nil":   {nil, http.StatusServiceUnavailable, "falta configurar la clave de TMDB"},
		"falla": {&meta.Cliente{Base: roto.URL, BaseImg: roto.URL, Clave: "K", Idioma: "es-MX", HTTP: roto.Client()}, http.StatusBadGateway, "TMDB no responde ahora mismo"},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			d := Deps{TMDB: c.tmdb, Solicitudes: solicitud.Nuevo(nil, nil, nil, nil)}
			for _, u := range []string{"/solicitar?q=matrix", "/solicitar?q=matrix&parcial=1"} {
				w := httptest.NewRecorder()
				solicitarGET(d)(w, httptest.NewRequest("GET", u, nil))
				if w.Code != c.codigo || !strings.Contains(w.Body.String(), c.aviso) {
					t.Errorf("%s: estado %d, quería %d con %q", u, w.Code, c.codigo, c.aviso)
				}
			}
		})
	}
}
