package arr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const acepClave = "CLAVE-PRUEBA-ARR"

// CA-1: Version lee `version` de GET /api/v3/system/status en Radarr y Sonarr; con 500 el error no lleva la clave.
func TestAceptacionVersion(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v3/system/status" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"version":"5.2.6"}`))
	}))
	defer ok.Close()
	mal := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "fallo", 500)
	}))
	defer mal.Close()

	destinos := []struct {
		nombre  string
		version func(base string) (string, error)
	}{
		{"radarr", func(b string) (string, error) {
			return NuevoRadarr(b, acepClave, "", "").Version(context.Background())
		}},
		{"sonarr", func(b string) (string, error) {
			return NuevoSonarr(b, acepClave, "", "").Version(context.Background())
		}},
	}
	for _, d := range destinos {
		t.Run(d.nombre, func(t *testing.T) {
			if v, err := d.version(ok.URL); err != nil || v != "5.2.6" {
				t.Fatalf("Version = %q, %v", v, err)
			}
			_, err := d.version(mal.URL)
			if err == nil || strings.Contains(err.Error(), acepClave) {
				t.Fatalf("error con 500 = %v", err)
			}
		})
	}
}

// CA-1: URLBase quita usuario, contraseña, consulta y barra final.
func TestAceptacionURLBase(t *testing.T) {
	casos := []struct{ base, quiero string }{
		{"http://u:p@radarr:7878/?x=1", "http://radarr:7878"},
		{"http://sonarr:8989/", "http://sonarr:8989"},
	}
	for _, c := range casos {
		if got := NuevoRadarr(c.base, acepClave, "", "").URLBase(); got != c.quiero {
			t.Errorf("Radarr URLBase(%q) = %q, quería %q", c.base, got, c.quiero)
		}
		if got := NuevoSonarr(c.base, acepClave, "", "").URLBase(); got != c.quiero {
			t.Errorf("Sonarr URLBase(%q) = %q, quería %q", c.base, got, c.quiero)
		}
	}
}
