package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The key travels in the request but a network failure (closed server) does not show it in the error.
func TestComprobarRedSinClave(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	cl := &Cliente{Base: srv.URL, Clave: "CLAVE-RED", HTTP: srv.Client()}
	srv.Close()
	err := cl.Comprobar(context.Background())
	if err == nil || strings.Contains(err.Error(), "CLAVE-RED") {
		t.Fatalf("error = %v", err)
	}
}
