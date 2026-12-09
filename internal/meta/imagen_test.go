package meta

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestDescargarImagenRutaSinBarra(t *testing.T) {
	var pedida atomic.Value
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedida.Store(r.URL.Path)
		w.Write([]byte("OK"))
	}))
	defer ts.Close()
	c := &Cliente{BaseImg: ts.URL, HTTP: ts.Client()}
	dest := filepath.Join(t.TempDir(), "a.jpg")
	if err := c.DescargarImagen(context.Background(), "w185", "a.jpg", dest); err != nil {
		t.Fatal(err)
	}
	if p, _ := pedida.Load().(string); p != "/w185/a.jpg" {
		t.Errorf("requested path %q", p)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "OK" {
		t.Errorf("dest: %v %q", err, b)
	}
}
