package meta

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// A body that is not JSON gives a parse error without touching the key.
func TestTendenciasJSONInvalido(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/3/trending/all/week", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `no es json`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := &Cliente{Base: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}
	if _, err := c.Tendencias(context.Background()); err == nil {
		t.Fatal("wanted an error")
	}
}
