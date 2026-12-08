package web

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

// errorPagina responde 500 sin detalles y registra la ruta y el error.
func TestErrorPaginaRegistraElError(t *testing.T) {
	var buf bytes.Buffer
	previo := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previo) })
	w := httptest.NewRecorder()
	errorPagina(w, httptest.NewRequest("GET", "/title/7", nil), errors.New("fallo de prueba"))
	if w.Code != 500 || strings.Contains(w.Body.String(), "fallo de prueba") {
		t.Errorf("respuesta %d %q", w.Code, w.Body.String())
	}
	if l := buf.String(); !strings.Contains(l, "ruta=/title/7") || !strings.Contains(l, "fallo de prueba") {
		t.Errorf("registro %q sin ruta o error", l)
	}
}
