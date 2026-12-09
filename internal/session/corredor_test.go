package session

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/hls"
	"github.com/PMolina00/maku/internal/keyframes"
	"github.com/PMolina00/maku/internal/playplan"
	"github.com/PMolina00/maku/internal/testmedia"
)

const totalGOP = 11.0

// nuevo creates a corredor over archivo in a directory under DirTemp and closes it when done.
func nuevo(t *testing.T, cfg Config) *Corredor {
	t.Helper()
	ff, _ := testmedia.Herramientas(t)
	if cfg.FFmpeg == "" {
		cfg.FFmpeg = ff
	}
	cfg.Ejecutor = ffrun.New(ffrun.DefaultConfig())
	cfg.Dir = filepath.Join(testmedia.DirTemp(t), "corredor")
	c, err := Nuevo(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Cerrar() })
	return c
}

func iniciosVideo(t *testing.T, archivo string) []float64 {
	t.Helper()
	_, fp := testmedia.Herramientas(t)
	kf, err := keyframes.Indexar(context.Background(), fp, archivo)
	if err != nil {
		t.Fatal(err)
	}
	ini := keyframes.Segmentar(kf, totalGOP, 1)
	if len(ini) != 5 {
		t.Fatalf("inicios = %v, expected 5", ini)
	}
	return ini
}

func ctxTest(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// verifica requests segment n and checks its shape and expected tfdt.
func verifica(t *testing.T, c *Corredor, ctx context.Context, n int) {
	t.Helper()
	s, err := c.Segmento(ctx, n)
	if err != nil {
		t.Fatalf("Segmento(%d): %v", n, err)
	}
	c.mu.Lock()
	esc := c.escala
	c.mu.Unlock()
	if len(s) < 8 || string(s[4:8]) != "moof" {
		t.Fatalf("segment %d does not start with moof", n)
	}
	if solo, err := hls.SoloFragmentos(s); err != nil || !bytes.Equal(solo, s) {
		t.Fatalf("segment %d has boxes other than moof/mdat (%v)", n, err)
	}
	got, err := hls.PrimerTfdt(s)
	if err != nil {
		t.Fatal(err)
	}
	if want := uint64(math.Round(c.cfg.Inicios[n] * float64(esc))); got != want {
		t.Fatalf("segment %d: tfdt %d, want %d", n, got, want)
	}
}

func TestVideoSecuencial(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{Entrada: archivo, Stream: 0, Tipo: Video, Inicios: iniciosVideo(t, archivo), Total: totalGOP})
	ctx := ctxTest(t)
	h, err := c.Init(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if string(h[4:8]) != "ftyp" || !bytes.Contains(h, []byte("moov")) {
		t.Fatal("Init must be ftyp+moov")
	}
	for n := 0; n < 5; n++ {
		verifica(t, c, ctx, n)
	}
	if _, err := c.Segmento(ctx, 5); !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("out of range: %v", err)
	}
	if _, err := c.Segmento(ctx, -1); !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("negative: %v", err)
	}
}

func TestVideoSeekYCerrar(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{Entrada: archivo, Stream: 0, Tipo: Video, Inicios: iniciosVideo(t, archivo), Total: totalGOP})
	ctx := ctxTest(t)
	for _, n := range []int{3, 1, 4} {
		verifica(t, c, ctx, n)
	}
	if a := c.arranques.Load(); a < 2 {
		t.Fatalf("arranques = %d, expected restarts (>= 2)", a)
	}
	c.mu.Lock()
	r := c.run
	c.mu.Unlock()
	if err := c.Cerrar(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.cfg.Dir); !os.IsNotExist(err) {
		t.Fatalf("the directory must be removed: %v", err)
	}
	if err := c.Cerrar(); err != nil {
		t.Fatalf("Cerrar is not idempotent: %v", err)
	}
	if r != nil && r.viva() {
		t.Fatal("the ffmpeg process is still alive")
	}
}

func TestAudioCopy(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	cfg := Config{Entrada: archivo, Stream: 1, Tipo: Audio, Accion: playplan.Copiar,
		Inicios: hls.IniciosAudio(totalGOP, 2), Total: totalGOP}
	continuo(t, nuevo(t, cfg), ctxTest(t), 0, 5, false) // continuous run from 0
	continuo(t, nuevo(t, cfg), ctxTest(t), 3, 5, true)  // seek: the run starts at 3
}

func TestAudioFLACDeAC3(t *testing.T) {
	archivo := testmedia.MKV(t) // streams: 0 video, 1 stereo AAC, 2 AC3 5.1
	cfg := Config{Entrada: archivo, Stream: 2, Tipo: Audio, Accion: playplan.AFLAC,
		Inicios: hls.IniciosAudio(4, 1), Total: 4}
	continuo(t, nuevo(t, cfg), ctxTest(t), 0, 3, false)
	continuo(t, nuevo(t, cfg), ctxTest(t), 2, 3, true)
}

// continuo requests segments desde..hasta of a single run and checks their tfdt: close to the
// playlist start (< 50 ms), exact for the first one if exacto, and continuous between consecutive ones.
func continuo(t *testing.T, c *Corredor, ctx context.Context, desde, hasta int, exacto bool) {
	t.Helper()
	var prev uint64
	for n := desde; n <= hasta; n++ {
		s, err := c.Segmento(ctx, n)
		if err != nil {
			t.Fatalf("Segmento(%d): %v", n, err)
		}
		c.mu.Lock()
		esc := float64(c.escala)
		c.mu.Unlock()
		got, err := hls.PrimerTfdt(s)
		if err != nil || string(s[4:8]) != "moof" {
			t.Fatalf("segment %d invalid (%v)", n, err)
		}
		t.Logf("segment %d: tfdt %d (%.4f s, start %.4f s)", n, got, float64(got)/esc, c.cfg.Inicios[n])
		if math.Abs(float64(got)/esc-c.cfg.Inicios[n]) > 0.05 {
			t.Fatalf("segment %d: tfdt far from the start", n)
		}
		if n == desde && exacto && got != uint64(math.Round(c.cfg.Inicios[n]*esc)) {
			t.Fatalf("first segment after seek: tfdt %d not exact", got)
		}
		if n > desde {
			d := float64(got-prev) / esc
			if got <= prev || math.Abs(d-(c.cfg.Inicios[n]-c.cfg.Inicios[n-1])) > 0.05 {
				t.Fatalf("segment %d: tfdt jump of %.4f s is not continuous", n, d)
			}
		}
		prev = got
	}
}

func TestFreno(t *testing.T) {
	ff, _ := testmedia.Herramientas(t)
	// Wrapper that adds -re: ffmpeg produces at real-time speed and the throttle is deterministic.
	envoltorio := filepath.Join(testmedia.DirTemp(t), "ffmpeg-re.sh")
	if err := os.WriteFile(envoltorio, []byte("#!/bin/sh\nexec "+ff+" -re \"$@\"\n"), 0o755); err != nil {
		t.Skip("cannot create the ffmpeg wrapper: ", err)
	}
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{FFmpeg: envoltorio, Entrada: archivo, Stream: 0, Tipo: Video,
		Inicios: iniciosVideo(t, archivo), Total: totalGOP, Freno: 2 * time.Second})
	ctx := ctxTest(t)
	verifica(t, c, ctx, 0)
	c.mu.Lock()
	r := c.run
	c.mu.Unlock()
	if !r.proc.Pausado() {
		t.Fatal("the process should be paused after requesting only segment 0")
	}
	verifica(t, c, ctx, 2) // request a later one: it resumes and completes
	if c.arranques.Load() != 1 {
		t.Fatalf("arranques = %d, it should not restart", c.arranques.Load())
	}
}

func TestErrorDeFFmpeg(t *testing.T) {
	c := nuevo(t, Config{Entrada: filepath.Join(testmedia.DirTemp(t), "no-existe.mkv"), Stream: 0, Tipo: Video,
		Inicios: []float64{0, 2}, Total: 4, Espera: 20 * time.Second})
	ctx := ctxTest(t)
	ini := time.Now()
	_, err := c.Segmento(ctx, 0)
	if err == nil {
		t.Fatal("expected an error")
	}
	if d := time.Since(ini); d > 15*time.Second {
		t.Fatalf("took %v to fail", d)
	}
	t.Logf("error: %v", err)
	if _, err := c.Segmento(ctx, 0); err == nil || c.arranques.Load() != 2 {
		t.Fatalf("the next request should retry (arranques=%d, err=%v)", c.arranques.Load(), err)
	}
}

// Track switch mid-playback: Init and an intermediate segment arrive at the same time.
// Init must not force segment 0 nor restart the seek's run.
func TestInitConcurrenteConSeek(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{Entrada: archivo, Stream: 1, Tipo: Audio, Accion: playplan.Copiar,
		Inicios: hls.IniciosAudio(totalGOP, 2), Total: totalGOP})
	ctx := ctxTest(t)
	errs := make(chan error, 2)
	go func() { _, err := c.Init(ctx); errs <- err }()
	go func() { _, err := c.Segmento(ctx, 3); errs <- err }()
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if n := c.arranques.Load(); n > 2 {
		t.Fatalf("%d ffmpeg starts: Init and the seek are fighting", n)
	}
}

func TestSegmentoBorradoSeRegenera(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{Entrada: archivo, Stream: 0, Tipo: Video, Inicios: iniciosVideo(t, archivo), Total: totalGOP})
	ctx := ctxTest(t)
	for n := 0; n < 3; n++ {
		verifica(t, c, ctx, n)
	}
	if err := os.Remove(c.ruta(1)); err != nil {
		t.Fatal(err)
	}
	verifica(t, c, ctx, 1)
}

// TestAudioRaroTranscodificado: uncommon codecs arrive as FLAC and as AAC with
// valid segments and continuous tfdt. Each subtest skips if ffmpeg cannot encode the codec.
func TestAudioRaroTranscodificado(t *testing.T) {
	casos := []struct {
		nombre, codec string
		args          []string
	}{
		{"dts", "dca", []string{"-strict", "-2"}},
		{"pcm24", "pcm_s24le", nil},
		{"vorbis", "libvorbis", nil},
		{"mp2", "mp2", nil},
		{"truehd", "truehd", []string{"-strict", "-2"}},
	}
	for _, k := range casos {
		for _, acc := range []playplan.Accion{playplan.AFLAC, playplan.AAAC} {
			t.Run(k.nombre+"/"+string(acc), func(t *testing.T) {
				archivo := testmedia.MKVAudio(t, k.codec, k.args...)
				cfg := Config{Entrada: archivo, Stream: 1, Tipo: Audio, Accion: acc,
					Inicios: hls.IniciosAudio(4, 1), Total: 4}
				continuo(t, nuevo(t, cfg), ctxTest(t), 0, 3, false)
				continuo(t, nuevo(t, cfg), ctxTest(t), 2, 3, true)
			})
		}
	}
}

// After a seek the same run must keep cutting segments (with ffmpeg >= 5 the cuts are
// relative: if passed as absolute it does not cut and everything ends up in one giant segment).
func TestVideoSeekSigueCortando(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{Entrada: archivo, Stream: 0, Tipo: Video, Inicios: iniciosVideo(t, archivo), Total: totalGOP})
	ctx := ctxTest(t)
	for _, n := range []int{1, 2, 3, 4} {
		verifica(t, c, ctx, n)
	}
	if a := c.arranques.Load(); a != 1 {
		t.Fatalf("arranques = %d: the seek run did not produce the following segments", a)
	}
	// Each segment must last its own length: 2 cannot also contain 3 and 4.
	for _, n := range []int{1, 2, 3} {
		fi, err := os.Stat(c.ruta(n))
		if err != nil {
			t.Fatal(err)
		}
		ult, err := os.Stat(c.ruta(4))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Size() > 4*ult.Size()+200_000 {
			t.Fatalf("segment %d suspiciously large (%d bytes)", n, fi.Size())
		}
	}
}
