package web

import (
	"net/http"
	"strings"
	"testing"
)

// TestSolicitarJSContenidoV204 comprueba que el script publicado trae los comportamientos de la búsqueda en vivo.
func TestSolicitarJSContenidoV204(t *testing.T) {
	estado, js := entornoTarjetas(t)("/assets/solicitar.js")
	if estado != http.StatusOK {
		t.Fatalf("estado %d, quería 200", estado)
	}
	for nombre, quiere := range map[string]string{
		"espera":     "300",
		"umbral":     "texto.length < 2",
		"cancelar":   "AbortController",
		"parcial":    "parcial=1",
		"url":        "history.replaceState",
		"vacío":      "/solicitar?parcial=1",
		"fallo":      "/solicitar?q=",
		"anuncio":    "sol-anuncio",
		"resultados": "sol-resultados",
		"cancelado":  "AbortError",
	} {
		if !strings.Contains(js, quiere) {
			t.Errorf("%s: solicitar.js no contiene %q", nombre, quiere)
		}
	}
}
