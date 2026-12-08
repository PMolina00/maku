package web

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestMismoOrigenCasosInternos(t *testing.T) {
	casos := []struct {
		nombre, origin, sec string
		quiere              bool
	}{
		{"sin cabeceras", "", "", true},
		{"origen propio", "http://ejemplo.test", "", true},
		{"origen de otro host", "http://otro.example", "", false},
		{"origen inválido", "http://%zz", "", false},
		{"cross-site", "", "cross-site", false},
		{"same-origin", "http://ejemplo.test", "same-origin", true},
	}
	for _, c := range casos {
		r := httptest.NewRequest(http.MethodPost, "http://ejemplo.test/x", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.sec != "" {
			r.Header.Set("Sec-Fetch-Site", c.sec)
		}
		if got := mismoOrigen(r); got != c.quiere {
			t.Errorf("%s: %v, quería %v", c.nombre, got, c.quiere)
		}
	}
}
