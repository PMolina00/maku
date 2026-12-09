package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const acepClaveTMDB = "CLAVE-PRUEBA-TMDB"

// Comprobar does GET /3/configuration; nil on 200 and an error without the key on 401.
func TestAceptacionComprobar(t *testing.T) {
	casos := []struct {
		nombre string
		codigo int
		hayErr bool
	}{
		{"200 returns nil", 200, false},
		{"401 returns error without key", 401, true},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			var metodo, ruta string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				metodo, ruta = r.Method, r.URL.Path
				if c.codigo != 200 {
					http.Error(w, "no autorizado", c.codigo)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"images":{}}`))
			}))
			defer srv.Close()
			cl := &Cliente{Base: srv.URL, Clave: acepClaveTMDB, Idioma: "es-MX", HTTP: srv.Client()}
			err := cl.Comprobar(context.Background())
			if metodo != http.MethodGet || ruta != "/3/configuration" {
				t.Fatalf("request = %s %s", metodo, ruta)
			}
			if c.hayErr {
				if err == nil || strings.Contains(err.Error(), acepClaveTMDB) {
					t.Fatalf("error = %v", err)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
