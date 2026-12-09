package web

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

// errorPagina responds 500 without details and logs the path and the error.
func TestErrorPaginaRegistraElError(t *testing.T) {
	var buf bytes.Buffer
	previo := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previo) })
	w := httptest.NewRecorder()
	errorPagina(w, httptest.NewRequest("GET", "/title/7", nil), errors.New("test failure"))
	if w.Code != 500 || strings.Contains(w.Body.String(), "test failure") {
		t.Errorf("response %d %q", w.Code, w.Body.String())
	}
	if l := buf.String(); !strings.Contains(l, "ruta=/title/7") || !strings.Contains(l, "test failure") {
		t.Errorf("entry %q without a route or error", l)
	}
}
