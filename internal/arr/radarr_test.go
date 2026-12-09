package arr

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestComprobarErrorConservaCodigoYCuerpo(t *testing.T) {
	casos := []struct {
		nombre, cuerpo, wantMsg string
	}{
		{"json with message", `{"message":"boom"}`, "boom"},
		{"body without message", "  fallo plano \n", "fallo plano"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(500)
				w.Write([]byte(c.cuerpo))
			}))
			defer srv.Close()
			err := NuevoRadarr(srv.URL, "secreta", "", "").Comprobar(context.Background())
			var eh *ErrorHTTP
			if !errors.As(err, &eh) || eh.Codigo != 500 || string(eh.Cuerpo) != c.cuerpo || eh.Mensaje != c.wantMsg {
				t.Fatalf("error = %#v", err)
			}
		})
	}
}

func TestResolverListasVacias(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()
	c := NuevoRadarr(srv.URL, "k", "", "")
	if _, err := c.resolverPerfil(context.Background(), ""); err == nil {
		t.Error("resolverPerfil: expected an error with empty list")
	}
	if _, err := c.resolverRaiz(context.Background(), ""); err == nil {
		t.Error("resolverRaiz: expected an error with empty list")
	}
}

func TestComprobarFalloDeRedSinURL(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL
	srv.Close()
	err := NuevoRadarr(base, "secreta", "", "").Comprobar(context.Background())
	if err == nil || strings.Contains(err.Error(), base) || strings.Contains(err.Error(), "secreta") {
		t.Fatalf("error = %v", err)
	}
}

// A base with a trailing slash must not produce "//api/..." and a redirect is an error, not a 200.
func TestBaseConBarraFinalYRedireccion(t *testing.T) {
	var rutas []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rutas = append(rutas, r.URL.Path)
		if r.URL.Path != "/api/v3/system/status" {
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	}))
	defer srv.Close()
	if err := NuevoRadarr(srv.URL+"/", "k", "", "").Comprobar(context.Background()); err != nil {
		t.Fatalf("base with trailing slash: %v (paths %v)", err, rutas)
	}
	c := nuevoCliente(srv.URL, "k", "", "")
	if err := c.pedir(context.Background(), http.MethodGet, "/otra", nil, nil); err == nil {
		t.Fatal("a redirect must return an error")
	}
}
