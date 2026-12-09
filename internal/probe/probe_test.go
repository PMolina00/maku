package probe

import (
	"encoding/json"
	"os"
	"testing"
)

func TestCodecs(t *testing.T) {
	datos, err := os.ReadFile("testdata/codecs.json")
	if err != nil {
		t.Fatal(err)
	}
	var casos map[string]struct {
		Esperado string
		Streams  json.RawMessage
	}
	if err := json.Unmarshal(datos, &casos); err != nil {
		t.Fatal(err)
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			mi, err := Parsear([]byte(`{"streams":` + string(c.Streams) + `}`))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Codecs(mi.Streams[0])
			if err != nil {
				t.Fatal(err)
			}
			if got != c.Esperado {
				t.Errorf("CODECS = %q, want %q", got, c.Esperado)
			}
		})
	}
}

func TestCodecsNoSoportado(t *testing.T) {
	if _, err := Codecs(Stream{Codec: "h264", Perfil: "Raro"}); err == nil {
		t.Error("expected an error for an unknown profile")
	}
}

func TestParsearMKV(t *testing.T) {
	datos, err := os.ReadFile("testdata/mkv.json")
	if err != nil {
		t.Fatal(err)
	}
	mi, err := Parsear(datos)
	if err != nil {
		t.Fatal(err)
	}
	if mi.Contenedor != "matroska,webm" || mi.Duracion != 3.504 || len(mi.Streams) != 5 {
		t.Fatalf("unexpected general info: %+v", mi)
	}
	v, a1, a2, sub, adj := mi.Streams[0], mi.Streams[1], mi.Streams[2], mi.Streams[3], mi.Streams[4]
	if v.Tipo != Video || v.Perfil != "High" || v.Nivel != 40 || v.Bits != 10 || !v.Default {
		t.Errorf("video: %+v", v)
	}
	if a1.Tipo != Audio || a1.Idioma != "jpn" || a1.Canales != 2 || a1.Titulo != "Japonés" || !a1.Default {
		t.Errorf("audio 1: %+v", a1)
	}
	if a2.Codec != "ac3" || a2.Canales != 6 || a2.Idioma != "eng" || a2.Default {
		t.Errorf("audio 2: %+v", a2)
	}
	if sub.Tipo != Subtitulo || !sub.Forced || sub.Idioma != "spa" {
		t.Errorf("subtitle: %+v", sub)
	}
	if adj.Tipo != Adjunto || adj.Archivo != "fuente.ttf" || adj.Mimetype != "font/ttf" {
		t.Errorf("attachment: %+v", adj)
	}
}

func TestParsearInvalido(t *testing.T) {
	if _, err := Parsear([]byte("no es json")); err == nil {
		t.Error("expected an error")
	}
}
