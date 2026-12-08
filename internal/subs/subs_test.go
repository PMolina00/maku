package subs

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/testmedia"
)

// sondear devuelve los streams de un archivo con la forma que guarda el store.
func sondear(t *testing.T, ffprobe, ruta string) []store.Stream {
	t.Helper()
	mi, err := probe.Ejecutar(context.Background(), ffprobe, ruta)
	if err != nil {
		t.Fatal(err)
	}
	tipos := map[probe.Tipo]string{probe.Video: "v", probe.Audio: "a", probe.Subtitulo: "s", probe.Adjunto: "att"}
	var out []store.Stream
	for _, p := range mi.Streams {
		x := store.Stream{Idx: int64(p.Indice), Type: tipos[p.Tipo], Codec: p.Codec, Title: p.Titulo}
		if x.Type == "att" && x.Title == "" {
			x.Title = p.Archivo
		}
		out = append(out, x)
	}
	return out
}

func TestExtraerMKV(t *testing.T) {
	ffmpeg, ffprobe := testmedia.Herramientas(t)
	mkv := testmedia.MKV(t)
	streams := sondear(t, ffprobe, mkv)
	dir := filepath.Join(testmedia.DirTemp(t), "subs", "1")
	if err := Extraer(context.Background(), ffrun.New(ffrun.DefaultConfig()), ffmpeg, mkv, streams, dir); err != nil {
		t.Fatal(err)
	}
	ps := Pistas(streams)
	if len(ps) != 2 {
		t.Fatalf("pistas = %+v", ps)
	}
	for _, p := range ps {
		for _, ext := range []string{".ass", ".vtt"} {
			f := filepath.Join(dir, strconv.FormatInt(p.Idx, 10)+ext)
			if fi, err := os.Stat(f); err != nil || fi.Size() == 0 {
				t.Errorf("%s: falta o vacío (%v)", f, err)
			}
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "fonts.json"))
	if !strings.Contains(string(b), "DejaVuSansMono-Oblique.ttf") {
		t.Errorf("fonts.json = %s", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "fonts", "DejaVuSansMono-Oblique.ttf")); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(dir + ".tmp"); !os.IsNotExist(err) {
		t.Error("queda el directorio temporal")
	}

	fi, _ := os.Stat(mkv)
	if !Listo(dir, fi.Size(), fi.ModTime().UnixNano(), nil) {
		t.Error("Listo debería ser true")
	}
	if Listo(dir, fi.Size()+1, fi.ModTime().UnixNano(), nil) || Listo(dir, fi.Size(), fi.ModTime().UnixNano()+1, nil) {
		t.Error("Listo debería ser false si cambia size o mtime")
	}
}

func TestExtraerSinSubtitulos(t *testing.T) {
	ffmpeg, ffprobe := testmedia.Herramientas(t)
	mp4 := testmedia.MP4(t)
	dir := filepath.Join(testmedia.DirTemp(t), "1")
	if err := Extraer(context.Background(), ffrun.New(ffrun.DefaultConfig()), ffmpeg, mp4, sondear(t, ffprobe, mp4), dir); err != nil {
		t.Fatal(err)
	}
	fi, _ := os.Stat(mp4)
	if !Listo(dir, fi.Size(), fi.ModTime().UnixNano(), nil) {
		t.Error("debería quedar marcado como listo")
	}
}

// No hay una muestra PGS sencilla de generar con ffmpeg: se prueba la construcción de argumentos.
func TestArgsPGSyVobSub(t *testing.T) {
	ss := []store.Stream{
		{Idx: 2, Type: "s", Codec: "hdmv_pgs_subtitle"},
		{Idx: 3, Type: "s", Codec: "dvd_subtitle"},
		{Idx: 4, Type: "s", Codec: "ass"},
	}
	args, _ := construirArgs("v.mkv", ss, "/t")
	linea := strings.Join(args, " ")
	if !strings.Contains(linea, "-map 0:2 -c:s copy -f sup /t/2.sup") ||
		!strings.Contains(linea, "-c:s ass /t/4.ass -map 0:4 -c:s webvtt /t/4.vtt") {
		t.Errorf("args = %s", linea)
	}
	if p := Pistas(ss); len(p) != 3 || p[0].Formato != "sup" || p[1].Formato != "vob" || p[2].Formato != "ass" {
		t.Errorf("pistas = %+v", p)
	}
}

func TestNombreFuenteSaneado(t *testing.T) {
	ss := []store.Stream{{Idx: 5, Type: "att", Title: "../x.ttf"}, {Idx: 6, Type: "att", Title: `..\..\y.OTF`},
		{Idx: 7, Type: "att", Title: "cover.jpg"}}
	args, fuentes := construirArgs("v.mkv", ss, "/t")
	if !slices.Equal(fuentes, []string{"x.ttf", "y.OTF"}) || !slices.Contains(args, "/t/fonts/x.ttf") {
		t.Errorf("fuentes = %v, args = %v", fuentes, args)
	}
}
