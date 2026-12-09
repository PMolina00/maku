package meta

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

// DescargarImagen downloads BaseImg/<tam>/<ruta> atomically and fails without leaving dest if it exceeds 5 MB.
func TestAceptacionDescargarImagen(t *testing.T) {
	grande := bytes.Repeat([]byte("x"), 5<<20+1)
	var pedidaV atomic.Value
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pedidaV.Store(r.URL.Path)
		if r.URL.Path == "/w342/grande.jpg" {
			w.Write(grande)
			return
		}
		w.Write([]byte("BYTES"))
	}))
	defer ts.Close()
	c := &Cliente{Base: ts.URL, BaseImg: ts.URL, HTTP: ts.Client()}

	dest := filepath.Join(t.TempDir(), "w342", "abc.jpg")
	if err := c.DescargarImagen(context.Background(), "w342", "/abc.jpg", dest); err != nil {
		t.Fatal(err)
	}
	if pedida, _ := pedidaV.Load().(string); pedida != "/w342/abc.jpg" {
		t.Errorf("requested path %q", pedida)
	}
	if b, err := os.ReadFile(dest); err != nil || string(b) != "BYTES" {
		t.Errorf("dest: %v %q", err, b)
	}

	dest2 := filepath.Join(t.TempDir(), "w342", "grande.jpg")
	if err := c.DescargarImagen(context.Background(), "w342", "/grande.jpg", dest2); err == nil {
		t.Error("a response larger than 5 MB must fail")
	}
	for _, p := range []string{dest2, dest2 + ".tmp"} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s must not exist", p)
		}
	}
}
