package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestSolicitarJSContenido checks that the published script carries the live search behaviours.
func TestSolicitarJSContenido(t *testing.T) {
	estado, js := entornoTarjetas(t)("/assets/solicitar.js")
	if estado != http.StatusOK {
		t.Fatalf("status %d, want 200", estado)
	}
	for nombre, quiere := range map[string]string{
		"wait":      "300",
		"threshold": "texto.length < 2",
		"cancel":    "AbortController",
		"partial":   "parcial=1",
		"url":       "history.replaceState",
		"empty":     "/solicitar?parcial=1",
		"failure":   "/solicitar?q=",
		"notice":    "sol-anuncio",
		"results":   "sol-resultados",
		"cancelled": "AbortError",
	} {
		if !strings.Contains(js, quiere) {
			t.Errorf("%s: solicitar.js does not contain %q", nombre, quiere)
		}
	}
}
