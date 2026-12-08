package probe

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/testmedia"
)

func sondear(t *testing.T, ruta string) *MediaInfo {
	t.Helper()
	_, ffprobe := testmedia.Herramientas(t)
	mi, err := Ejecutar(context.Background(), ffprobe, ruta)
	if err != nil {
		t.Fatal(err)
	}
	return mi
}

func comprobar(t *testing.T, mi *MediaInfo, contenedor string, dur float64, quiero []Stream) {
	t.Helper()
	if !strings.Contains(mi.Contenedor, contenedor) || math.Abs(mi.Duracion-dur) > 0.5 {
		t.Errorf("contenedor %q duración %.2f, quiero %q ~%.1f", mi.Contenedor, mi.Duracion, contenedor, dur)
	}
	if len(mi.Streams) != len(quiero) {
		t.Fatalf("streams = %d, quiero %d: %+v", len(mi.Streams), len(quiero), mi.Streams)
	}
	for i, q := range quiero {
		g := mi.Streams[i]
		if g.Tipo != q.Tipo || g.Codec != q.Codec || g.Canales != q.Canales || g.Idioma != q.Idioma ||
			g.Archivo != q.Archivo || g.Mimetype != q.Mimetype {
			t.Errorf("stream %d = %+v, quiero %+v", i, g, q)
		}
	}
}

func TestMuestraMKV(t *testing.T) {
	mi := sondear(t, testmedia.MKV(t))
	comprobar(t, mi, "matroska", 4, []Stream{
		{Tipo: Video, Codec: "h264"},
		{Tipo: Audio, Codec: "aac", Canales: 2, Idioma: "jpn"},
		{Tipo: Audio, Codec: "ac3", Canales: 6, Idioma: "eng"},
		{Tipo: Subtitulo, Codec: "ass", Idioma: "spa"},
		{Tipo: Subtitulo, Codec: "subrip", Idioma: "eng"},
		{Tipo: Adjunto, Archivo: "DejaVuSansMono-Oblique.ttf", Mimetype: "font/ttf"},
	})
	for i, quiero := range map[int]string{0: "avc1.64", 1: "mp4a.40.2"} {
		got, err := Codecs(mi.Streams[i])
		if err != nil || !strings.HasPrefix(got, quiero) {
			t.Errorf("Codecs(stream %d) = %q, %v; quiero prefijo %q", i, got, err, quiero)
		}
	}
}

func TestMuestraMP4(t *testing.T) {
	mi := sondear(t, testmedia.MP4(t))
	comprobar(t, mi, "mp4", 3, []Stream{
		{Tipo: Video, Codec: "h264", Idioma: "und"},
		{Tipo: Audio, Codec: "aac", Canales: 1, Idioma: "und"},
	})
	if got, err := Codecs(mi.Streams[0]); err != nil || !strings.HasPrefix(got, "avc1.6400") {
		t.Errorf("Codecs H.264 = %q, %v", got, err)
	}
	if got, err := Codecs(mi.Streams[1]); err != nil || got != "mp4a.40.2" {
		t.Errorf("Codecs AAC = %q, %v", got, err)
	}
}

func TestMuestraAVI(t *testing.T) {
	mi := sondear(t, testmedia.AVI(t))
	comprobar(t, mi, "avi", 3, []Stream{
		{Tipo: Video, Codec: "mpeg4", Idioma: ""},
		{Tipo: Audio, Codec: "mp3", Canales: 1},
	})
}
