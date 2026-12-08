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

// nuevo crea un corredor sobre archivo en un directorio bajo DirTemp y lo cierra al terminar.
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
		t.Fatalf("inicios = %v, se esperaban 5", ini)
	}
	return ini
}

func ctxTest(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// verifica pide el segmento n y comprueba su forma y su tfdt esperado.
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
		t.Fatalf("segmento %d no empieza por moof", n)
	}
	if solo, err := hls.SoloFragmentos(s); err != nil || !bytes.Equal(solo, s) {
		t.Fatalf("segmento %d trae cajas que no son moof/mdat (%v)", n, err)
	}
	got, err := hls.PrimerTfdt(s)
	if err != nil {
		t.Fatal(err)
	}
	if want := uint64(math.Round(c.cfg.Inicios[n] * float64(esc))); got != want {
		t.Fatalf("segmento %d: tfdt %d, esperado %d", n, got, want)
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
		t.Fatal("Init debe ser ftyp+moov")
	}
	for n := 0; n < 5; n++ {
		verifica(t, c, ctx, n)
	}
	if _, err := c.Segmento(ctx, 5); !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("fuera de rango: %v", err)
	}
	if _, err := c.Segmento(ctx, -1); !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("negativo: %v", err)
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
		t.Fatalf("arranques = %d, se esperaban reinicios (>= 2)", a)
	}
	c.mu.Lock()
	r := c.run
	c.mu.Unlock()
	if err := c.Cerrar(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.cfg.Dir); !os.IsNotExist(err) {
		t.Fatalf("el directorio debe borrarse: %v", err)
	}
	if err := c.Cerrar(); err != nil {
		t.Fatalf("Cerrar no es idempotente: %v", err)
	}
	if r != nil && r.viva() {
		t.Fatal("queda el proceso ffmpeg vivo")
	}
}

func TestAudioCopy(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	cfg := Config{Entrada: archivo, Stream: 1, Tipo: Audio, Accion: playplan.Copiar,
		Inicios: hls.IniciosAudio(totalGOP, 2), Total: totalGOP}
	continuo(t, nuevo(t, cfg), ctxTest(t), 0, 5, false) // corrida continua desde 0
	continuo(t, nuevo(t, cfg), ctxTest(t), 3, 5, true)  // seek: la corrida arranca en 3
}

func TestAudioFLACDeAC3(t *testing.T) {
	archivo := testmedia.MKV(t) // streams: 0 vídeo, 1 AAC estéreo, 2 AC3 5.1
	cfg := Config{Entrada: archivo, Stream: 2, Tipo: Audio, Accion: playplan.AFLAC,
		Inicios: hls.IniciosAudio(4, 1), Total: 4}
	continuo(t, nuevo(t, cfg), ctxTest(t), 0, 3, false)
	continuo(t, nuevo(t, cfg), ctxTest(t), 2, 3, true)
}

// continuo pide los segmentos desde..hasta de una misma corrida y comprueba su tfdt: cerca del
// inicio de la playlist (< 50 ms), exacto en el primero si exacto, y continuo entre consecutivos.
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
			t.Fatalf("segmento %d inválido (%v)", n, err)
		}
		t.Logf("segmento %d: tfdt %d (%.4f s, inicio %.4f s)", n, got, float64(got)/esc, c.cfg.Inicios[n])
		if math.Abs(float64(got)/esc-c.cfg.Inicios[n]) > 0.05 {
			t.Fatalf("segmento %d: tfdt lejos del inicio", n)
		}
		if n == desde && exacto && got != uint64(math.Round(c.cfg.Inicios[n]*esc)) {
			t.Fatalf("primer segmento tras seek: tfdt %d no exacto", got)
		}
		if n > desde {
			d := float64(got-prev) / esc
			if got <= prev || math.Abs(d-(c.cfg.Inicios[n]-c.cfg.Inicios[n-1])) > 0.05 {
				t.Fatalf("segmento %d: salto de tfdt %.4f s no continuo", n, d)
			}
		}
		prev = got
	}
}

func TestFreno(t *testing.T) {
	ff, _ := testmedia.Herramientas(t)
	// Envoltorio que añade -re: ffmpeg produce a velocidad real y el freno es determinista.
	envoltorio := filepath.Join(testmedia.DirTemp(t), "ffmpeg-re.sh")
	if err := os.WriteFile(envoltorio, []byte("#!/bin/sh\nexec "+ff+" -re \"$@\"\n"), 0o755); err != nil {
		t.Skip("no se puede crear el envoltorio de ffmpeg: ", err)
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
		t.Fatal("el proceso debía quedar pausado tras pedir solo el segmento 0")
	}
	verifica(t, c, ctx, 2) // pide uno posterior: se reanuda y completa
	if c.arranques.Load() != 1 {
		t.Fatalf("arranques = %d, no debía reiniciar", c.arranques.Load())
	}
}

func TestErrorDeFFmpeg(t *testing.T) {
	c := nuevo(t, Config{Entrada: filepath.Join(testmedia.DirTemp(t), "no-existe.mkv"), Stream: 0, Tipo: Video,
		Inicios: []float64{0, 2}, Total: 4, Espera: 20 * time.Second})
	ctx := ctxTest(t)
	ini := time.Now()
	_, err := c.Segmento(ctx, 0)
	if err == nil {
		t.Fatal("se esperaba error")
	}
	if d := time.Since(ini); d > 15*time.Second {
		t.Fatalf("tardó %v en fallar", d)
	}
	t.Logf("error: %v", err)
	if _, err := c.Segmento(ctx, 0); err == nil || c.arranques.Load() != 2 {
		t.Fatalf("la siguiente petición debía reintentar (arranques=%d, err=%v)", c.arranques.Load(), err)
	}
}

// Cambio de pista a mitad de reproducción: Init y un segmento intermedio llegan a la vez.
// Init no debe forzar el segmento 0 ni reiniciar la corrida del seek.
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
		t.Fatalf("%d arranques de ffmpeg: Init y el seek se pelean", n)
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

// TestAudioRaroTranscodificado (M-26): códecs poco comunes llegan como FLAC y como AAC con
// segmentos válidos y tfdt continuo. Cada subtest salta si el ffmpeg no sabe codificar el códec.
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

// Tras un seek la misma corrida debe seguir cortando segmentos (con ffmpeg >= 5 los cortes son
// relativos: si se pasan absolutos no corta y todo acaba en un único segmento gigante).
func TestVideoSeekSigueCortando(t *testing.T) {
	archivo := testmedia.MKVGOP(t)
	c := nuevo(t, Config{Entrada: archivo, Stream: 0, Tipo: Video, Inicios: iniciosVideo(t, archivo), Total: totalGOP})
	ctx := ctxTest(t)
	for _, n := range []int{1, 2, 3, 4} {
		verifica(t, c, ctx, n)
	}
	if a := c.arranques.Load(); a != 1 {
		t.Fatalf("arranques = %d: la corrida del seek no produjo los segmentos siguientes", a)
	}
	// Cada segmento debe durar lo suyo: el 2 no puede contener también el 3 y el 4.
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
			t.Fatalf("segmento %d sospechosamente grande (%d bytes)", n, fi.Size())
		}
	}
}
