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
			t.Errorf("%s: %v, want %v", c.nombre, got, c.quiere)
		}
	}
}

// State-changing API endpoints refuse a foreign Origin even without registering the check themselves.
func TestConOrigenBloqueaPostAjeno(t *testing.T) {
	h := conOrigen(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for _, c := range []struct {
		metodo, origin string
		quiere         int
	}{
		{http.MethodPost, "http://evil.example", http.StatusForbidden},
		{http.MethodPost, "", http.StatusNoContent},
		{http.MethodPost, "http://ejemplo.test", http.StatusNoContent},
		{http.MethodGet, "http://evil.example", http.StatusNoContent},
	} {
		r := httptest.NewRequest(c.metodo, "http://ejemplo.test/api/progreso/1", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.quiere {
			t.Errorf("%s with Origin %q: %d, want %d", c.metodo, c.origin, w.Code, c.quiere)
		}
	}
}

// Every response carries the basic hardening headers.
func TestCabecerasDeSeguridad(t *testing.T) {
	h := conCabeceras(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/login", nil))
	for k, v := range map[string]string{"X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Referrer-Policy": "same-origin"} {
		if got := w.Header().Get(k); got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}
