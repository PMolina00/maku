package session

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/hls"
	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/playplan"
	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/testmedia"
)

// Un AVI MPEG-4 no se decodifica en el navegador: sin artefacto es Externo; con él, HLS con el vídeo
// del artefacto y el audio del original, ambos con tfdt 0 y la misma duración.
func TestGestorVersionCompatible(t *testing.T) {
	ffmpeg, ffprobe := testmedia.Herramientas(t)
	cola := optim.Nueva(optim.Opciones{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: ffmpeg, FFprobe: ffprobe,
		Dir: filepath.Join(testmedia.DirTemp(t), "optim")})
	ctx, cancel := context.WithCancel(context.Background())
	cola.Iniciar(ctx)
	t.Cleanup(func() { cancel(); cola.Esperar() })
	g, id, ruta, _ := montarGestor(t, testmedia.AVI, Opciones{Optim: cola})

	chrome := playplan.Caps{Video: map[string]bool{"h264": true}, Audio: map[string]bool{"aac": true, "flac": true}}
	s, err := g.Abrir(ctx, id, ruta, chrome)
	if err != nil || s.Plan().Via != playplan.Externo || s.Plan().Video < 0 {
		t.Fatalf("sin artefacto: %v, plan %+v", err, s.Plan())
	}
	cola.Encolar(optim.Trabajo{FileID: id, Entrada: ruta, Duracion: 3})
	for fin := time.Now().Add(90 * time.Second); cola.Estado(id, ruta).Fase != optim.FaseHecho; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(fin) || cola.Estado(id, ruta).Fase == optim.FaseError {
			t.Fatalf("la cola no terminó: %+v", cola.Estado(id, ruta))
		}
	}
	s, err = g.Abrir(ctx, id, ruta, chrome)
	if err != nil || s.Plan().Via != playplan.HLS || !strings.HasPrefix(s.Plan().Codecs, "avc1.64") ||
		!strings.Contains(s.Plan().Motivo, "versión compatible") {
		t.Fatalf("con artefacto: %v, plan %+v", err, s.Plan())
	}
	if b, err := s.Init(ctx, "v"); err != nil || len(b) == 0 {
		t.Fatalf("init vídeo: %v", err)
	}
	for _, r := range []string{"v", "a0"} {
		b, err := s.Segmento(ctx, r, 0)
		if err != nil || !strings.Contains(string(b[:min(len(b), 12)]), "moof") {
			t.Fatalf("segmento %s: %v", r, err)
		}
		if tf, err := hls.PrimerTfdt(b); err != nil || tf != 0 {
			t.Errorf("segmento %s: tfdt %d (%v), se esperaba 0", r, tf, err)
		}
	}
	mi, err := probe.Ejecutar(ctx, ffprobe, cola.Ruta(id))
	if err != nil || math.Abs(mi.Duracion-s.Duracion()) > 0.1 {
		t.Errorf("duración del artefacto %v frente a la del original %v (%v)", mi.Duracion, s.Duracion(), err)
	}
}
