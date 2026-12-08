package assets

import "testing"

func TestIndexEmbebido(t *testing.T) {
	datos, err := FS.ReadFile("static/index.html")
	if err != nil {
		t.Fatalf("no se pudo leer index.html del embed: %v", err)
	}
	if len(datos) == 0 {
		t.Fatal("index.html está vacío")
	}
}

func TestVendorSubtitulosEmbebido(t *testing.T) {
	for _, f := range []string{
		"subs.js", "vendor/jassub/jassub.es.js", "vendor/jassub/jassub-worker.js", "vendor/jassub/jassub-worker.wasm",
		"vendor/jassub/jassub-worker-modern.wasm", "vendor/jassub/default.woff2", "vendor/jassub/LICENSE",
		"vendor/libpgs/libpgs.js", "vendor/libpgs/libpgs.worker.js", "vendor/libpgs/LICENSE",
	} {
		if b, err := FS.ReadFile("static/" + f); err != nil || len(b) == 0 {
			t.Errorf("falta %s: %v", f, err)
		}
	}
}
