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

// An MPEG-4 AVI is not decoded in the browser: without an artifact it is Externo; with one, HLS with
// the artifact's video and the original's audio, both with tfdt 0 and the same duration.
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
		t.Fatalf("without artifact: %v, plan %+v", err, s.Plan())
	}
	cola.Encolar(optim.Trabajo{FileID: id, Entrada: ruta, Duracion: 3})
	for fin := time.Now().Add(90 * time.Second); cola.Estado(id, ruta).Fase != optim.FaseHecho; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(fin) || cola.Estado(id, ruta).Fase == optim.FaseError {
			t.Fatalf("the queue did not finish: %+v", cola.Estado(id, ruta))
		}
	}
	s, err = g.Abrir(ctx, id, ruta, chrome)
	if err != nil || s.Plan().Via != playplan.HLS || !strings.HasPrefix(s.Plan().Codecs, "avc1.64") ||
		!strings.Contains(s.Plan().Motivo, "compatible version") {
		t.Fatalf("with artifact: %v, plan %+v", err, s.Plan())
	}
	if b, err := s.Init(ctx, "v"); err != nil || len(b) == 0 {
		t.Fatalf("video init: %v", err)
	}
	for _, r := range []string{"v", "a0"} {
		b, err := s.Segmento(ctx, r, 0)
		if err != nil || !strings.Contains(string(b[:min(len(b), 12)]), "moof") {
			t.Fatalf("segment %s: %v", r, err)
		}
		if tf, err := hls.PrimerTfdt(b); err != nil || tf != 0 {
			t.Errorf("segment %s: tfdt %d (%v), expected 0", r, tf, err)
		}
	}
	mi, err := probe.Ejecutar(ctx, ffprobe, cola.Ruta(id))
	if err != nil || math.Abs(mi.Duracion-s.Duracion()) > 0.1 {
		t.Errorf("artifact duration %v vs original %v (%v)", mi.Duracion, s.Duracion(), err)
	}
}
