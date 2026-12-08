package meta

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Un cuerpo que no es JSON da error de interpretación sin tocar la clave.
func TestTendenciasJSONInvalido(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/3/trending/all/week", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `no es json`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
	if _, err := c.Tendencias(context.Background()); err == nil {
		t.Fatal("quería error")
	}
}
