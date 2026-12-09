package web

import (
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

func TestFichaYHeroeEmitenAmbSoloConColorValido(t *testing.T) {
	srv, ck, _, st, id := entornoIdentificar(t, false)
	if err := st.GuardarMeta(store.Meta{TitleID: id, Titulo: "Heat"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for color, quiere := range map[string]bool{"#aa22cc": true, store.ColorNinguno: false, "red;x:y": false} {
		if err := st.GuardarColor(id, color); err != nil {
			t.Fatal(err)
		}
		for _, ruta := range []string{"/title/" + itoa64(id), "/"} {
			_, c := pedir(t, srv.URL+ruta, ck, "")
			if got := strings.Contains(c, "--amb:#aa22cc"); got != quiere {
				t.Errorf("%s with color %q: --amb present = %v", ruta, color, got)
			}
			if strings.Contains(c, "x:y") {
				t.Errorf("%s emitted an unvalidated color", ruta)
			}
		}
	}
}
