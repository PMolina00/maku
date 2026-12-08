package ui

import (
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

func TestNombresLegibles(t *testing.T) {
	for crudo, want := range map[string]string{"mov,mp4,m4a,3gp,3g2,mj2": "MP4", "matroska,webm": "MKV", "avi": "AVI", "webm": "WebM", "xyz": "XYZ"} {
		if got := contenedor(crudo); got != want {
			t.Errorf("contenedor(%q) = %q, quería %q", crudo, got, want)
		}
	}
	if got := pista(store.Stream{Type: "a", Lang: "und", Codec: "aac"}); got != "Sin idioma · aac" {
		t.Errorf("pista und = %q", got)
	}
	if got := resumen([]store.Stream{{Type: "a"}, {Type: "s"}}); got != "1 audio · 1 subtítulo" {
		t.Errorf("resumen = %q", got)
	}
	if got := resumen([]store.Stream{{Type: "a"}, {Type: "a"}}); got != "2 audios · 0 subtítulos" {
		t.Errorf("resumen plural = %q", got)
	}
}

func TestEstiloAmbSoloColorValido(t *testing.T) {
	if got := estiloAmb("#aa22cc"); got != "--amb:#aa22cc;" {
		t.Errorf("color válido = %q", got)
	}
	for _, malo := range []string{"", "-", "red", "#fff", "#aa22cc;x:y", "url(x)", "#AA22CC"} {
		if got := estiloAmb(malo); got != "" {
			t.Errorf("estiloAmb(%q) = %q, quería vacío", malo, got)
		}
	}
}
