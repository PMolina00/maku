package ui

import (
	"context"
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

func TestNombresLegibles(t *testing.T) {
	for crudo, want := range map[string]string{"mov,mp4,m4a,3gp,3g2,mj2": "MP4", "matroska,webm": "MKV", "avi": "AVI", "webm": "WebM", "xyz": "XYZ"} {
		if got := contenedor(crudo); got != want {
			t.Errorf("contenedor(%q) = %q, want %q", crudo, got, want)
		}
	}
	if got := pista(context.Background(), store.Stream{Type: "a", Lang: "und", Codec: "aac"}); got != "No language · aac" {
		t.Errorf("und track = %q", got)
	}
	if got := resumen(context.Background(), []store.Stream{{Type: "a"}, {Type: "s"}}); got != "1 audio track · 1 subtitle" {
		t.Errorf("summary = %q", got)
	}
	if got := resumen(context.Background(), []store.Stream{{Type: "a"}, {Type: "a"}}); got != "2 audio tracks · 0 subtitles" {
		t.Errorf("plural summary = %q", got)
	}
}

func TestEstiloAmbSoloColorValido(t *testing.T) {
	if got := estiloAmb("#aa22cc"); got != "--amb:#aa22cc;" {
		t.Errorf("valid color = %q", got)
	}
	for _, malo := range []string{"", "-", "red", "#fff", "#aa22cc;x:y", "url(x)", "#AA22CC"} {
		if got := estiloAmb(malo); got != "" {
			t.Errorf("estiloAmb(%q) = %q, want empty", malo, got)
		}
	}
}
