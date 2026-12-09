package subs

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/testmedia"
)

const assMin = "[Script Info]\nScriptType: v4.00+\n\n[V4+ Styles]\nFormat: Name, Fontname, Fontsize\nStyle: Default,Arial,20\n\n" +
	"[Events]\nFormat: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text\n" +
	"Dialogue: 0,0:00:00.10,0:00:01.00,Default,,0,0,0,,Hola\n"

// videoConExternos copies the test MP4 to a temporary directory with an .es.srt (Latin-1) and an .eng.forced.ass.
func videoConExternos(t *testing.T) string {
	t.Helper()
	datos, err := os.ReadFile(testmedia.MP4(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := testmedia.DirTemp(t)
	v := filepath.Join(dir, "Peli (2020).mp4")
	for n, c := range map[string][]byte{
		"Peli (2020).mp4":            datos,
		"Peli (2020).es.srt":         []byte("1\n00:00:00,100 --> 00:00:01,000\nCanci\xf3n a\xf1o\n"),
		"Peli (2020).eng.forced.ass": []byte(assMin),
		"Otra (2020).es.srt":         []byte("x"),
		"Peli (2020).es.txt":         []byte("x"),
	} {
		if err := os.WriteFile(filepath.Join(dir, n), c, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return v
}

func TestExternosDetecta(t *testing.T) {
	ext := Externos(videoConExternos(t))
	if len(ext) != 2 || ext[0].Idioma != "eng" || !ext[0].Forzado || ext[1].Idioma != "spa" || ext[1].Forzado {
		t.Fatalf("externos = %+v", ext)
	}
}

func TestAsegurarExternos(t *testing.T) {
	ffmpeg, _ := testmedia.Herramientas(t)
	v := videoConExternos(t)
	dir := filepath.Join(testmedia.DirTemp(t), "subs", "1")
	ejec := ffrun.New(ffrun.DefaultConfig())
	if err := Asegurar(context.Background(), ejec, ffmpeg, v, nil, dir); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"1000.ass", "1000.vtt", "1001.ass", "1001.vtt"} {
		if fi, err := os.Stat(filepath.Join(dir, n)); err != nil || fi.Size() == 0 {
			t.Errorf("%s: missing or empty (%v)", n, err)
		}
	}
	// Latin-1 ends up as valid UTF-8.
	if b, _ := os.ReadFile(filepath.Join(dir, "1001.vtt")); !strings.Contains(string(b), "Canción año") {
		t.Errorf("vtt = %q", b)
	}
	fi, _ := os.Stat(v)
	listo := func() bool { return Listo(dir, fi.Size(), fi.ModTime().UnixNano(), Externos(v)) }
	if !listo() {
		t.Fatal("Listo should be true")
	}
	// Modifying an external invalidates the cache; so does adding one.
	srt := filepath.Join(filepath.Dir(v), "Peli (2020).es.srt")
	_ = os.WriteFile(srt, []byte("1\n00:00:00,100 --> 00:00:01,000\nOtro\n"), 0o644)
	_ = os.Chtimes(srt, time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	if listo() {
		t.Error("Listo should be false after modifying an external")
	}
	_ = os.WriteFile(filepath.Join(filepath.Dir(v), "Peli (2020).fr.vtt"), []byte("WEBVTT\n\n"), 0o644)
	if listo() {
		t.Error("Listo should be false after adding an external")
	}
}

func TestExternosSufijosBazarr(t *testing.T) {
	casos := []struct {
		video, sub, idioma string
		forzado, sordos    bool
		detecta            bool
	}{
		{"Peli (2020).mp4", "Peli (2020).es.srt", "spa", false, false, true},
		{"Peli (2020).mp4", "Peli (2020).es-MX.hi.srt", "es-419", false, true, true},
		{"Peli (2020).mp4", "Peli (2020).ES_419.srt", "es-419", false, false, true},
		{"Peli (2020).mp4", "Peli (2020).lat.srt", "es-419", false, false, true},
		{"Peli (2020).mp4", "Peli (2020).es-ES.srt", "spa", false, false, true},
		{"Peli (2020).mp4", "Peli (2020).pt-BR.srt", "pt-BR", false, false, true},
		{"Peli (2020).mp4", "Peli (2020).zh-TW.srt", "chi", false, false, true},
		{"Serie - S01E02.mkv", "Serie - S01E02.en.forced.srt", "eng", true, false, true},
		{"Serie - S01E02.mkv", "Serie - S01E02.forced.sdh.es-AR.srt", "es-419", true, true, true},
		{"Peli (2020).mp4", "Peli (2020) Extras.es.srt", "", false, false, false},
		{"Peli (2020).mp4", "Otra (2020).es.srt", "", false, false, false},
	}
	for _, c := range casos {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, c.sub), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		ext := Externos(filepath.Join(dir, c.video))
		if !c.detecta {
			if len(ext) != 0 {
				t.Errorf("%s must not be detected: %+v", c.sub, ext)
			}
			continue
		}
		if len(ext) != 1 || ext[0].Idioma != c.idioma || ext[0].Forzado != c.forzado || ext[0].Sordos != c.sordos {
			t.Errorf("%s = %+v", c.sub, ext)
		}
	}
	if got := (Externo{Forzado: true, Sordos: true}).Titulo(); got != "Externo · para sordos · forzado" {
		t.Errorf("title = %q", got)
	}
}
