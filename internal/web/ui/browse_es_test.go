package ui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
)

// The browse screens render in Spanish with the author's original wording.
func TestBrowseEnEspanol(t *testing.T) {
	ctx := i18n.ConLocale(context.Background(), i18n.ES)
	if got := resumen(ctx, []store.Stream{{Type: "a"}, {Type: "s"}, {Type: "s"}}); got != "1 audio · 2 subtítulos" {
		t.Errorf("resumen = %q", got)
	}
	if got := pista(ctx, store.Stream{Type: "a", Lang: "und", Codec: "aac", Channels: 6}); got != "Sin idioma · aac · 6 canales" {
		t.Errorf("pista = %q", got)
	}
	var b bytes.Buffer
	if err := Login("/x.css", "").Render(ctx, &b); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`lang="es"`, "Entrá a MAKU", "Ingresá tu contraseña", "<title>Entrar - maku</title>"} {
		if !strings.Contains(b.String(), s) {
			t.Errorf("login page without %q", s)
		}
	}
}
