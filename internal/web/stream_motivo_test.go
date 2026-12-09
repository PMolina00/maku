package web

import (
	"context"
	"testing"

	"github.com/PMolina00/maku/internal/i18n"
)

func TestMotivoPlanEnEspanol(t *testing.T) {
	es := i18n.ConLocale(context.Background(), i18n.ES)
	for in, want := range map[string]string{
		"no video: open in an external player":                    "sin vídeo: abrir en reproductor externo",
		"video hevc-10 not supported: open in an external player": "vídeo hevc-10 no soportado: abrir en reproductor externo",
		"compatible version · COPY / AUDIO→AAC":                   "versión compatible · COPIA / AUDIO→AAC",
		"DIRECT": "DIRECTO",
		"COPY":   "COPIA",
	} {
		if got := motivoPlan(es, in); got != want {
			t.Errorf("motivoPlan(%q) = %q, want %q", in, got, want)
		}
		if got := motivoPlan(context.Background(), in); got != in {
			t.Errorf("English motivoPlan(%q) = %q", in, got)
		}
	}
}

// The tags are English in the plan itself and in English mode.
func TestMotivoPlanInglesEnOrigen(t *testing.T) {
	es := i18n.ConLocale(context.Background(), i18n.ES)
	if got := motivoPlan(es, "COPY / AUDIO→AAC"); got != "COPIA / AUDIO→AAC" {
		t.Errorf("es: %q", got)
	}
	if got := motivoPlan(context.Background(), "DIRECT"); got != "DIRECT" {
		t.Errorf("en: %q", got)
	}
}
