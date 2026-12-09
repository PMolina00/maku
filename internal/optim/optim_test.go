package optim

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/testmedia"
)

func nuevaCola(t *testing.T) (*Cola, string, context.CancelFunc) {
	t.Helper()
	ffmpeg, ffprobe := testmedia.Herramientas(t)
	dir := filepath.Join(testmedia.DirTemp(t), "optim")
	c := Nueva(Opciones{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: ffmpeg, FFprobe: ffprobe, Dir: dir})
	ctx, cancel := context.WithCancel(context.Background())
	c.Iniciar(ctx)
	t.Cleanup(func() { cancel(); c.Esperar() })
	return c, dir, cancel
}

func esperar(t *testing.T, c *Cola, id int64, original, fase string) Estado {
	t.Helper()
	fin := time.Now().Add(90 * time.Second)
	for time.Now().Before(fin) {
		if e := c.Estado(id, original); e.Fase == fase {
			return e
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("phase %q not reached: %+v", fase, c.Estado(id, original))
	return Estado{}
}

func TestOptimizaAVI(t *testing.T) {
	c, _, _ := nuevaCola(t)
	avi := testmedia.AVI(t)
	c.Encolar(Trabajo{FileID: 7, Entrada: avi, Duracion: 3})
	e := esperar(t, c, 7, avi, FaseHecho)
	if e.Porcentaje != 100 {
		t.Errorf("percentage: %v", e.Porcentaje)
	}
	info, err := probe.Ejecutar(context.Background(), c.o.FFprobe, c.Ruta(7))
	if err != nil || len(info.Streams) != 1 || info.Streams[0].Tipo != probe.Video || info.Streams[0].Codec != "h264" || info.Streams[0].Bits != 8 {
		t.Fatalf("unexpected artifact: %v %+v", err, info)
	}
	if info.Duracion < 2.5 || info.Duracion > 3.5 {
		t.Errorf("duration %v", info.Duracion)
	}
	kf, err := c.Keyframes(7)
	if err != nil || len(kf) < 2 || kf[0] != 0 {
		t.Errorf("keyframes: %v %v", kf, err)
	}
}

func TestIdempotenteEInvalidacion(t *testing.T) {
	c, _, _ := nuevaCola(t)
	avi := testmedia.AVI(t)
	c.Encolar(Trabajo{FileID: 1, Entrada: avi, Duracion: 3})
	c.Encolar(Trabajo{FileID: 1, Entrada: avi, Duracion: 3})
	c.mu.Lock()
	n := len(c.cola)
	c.mu.Unlock()
	if n > 1 {
		t.Errorf("duplicate job in queue: %d", n)
	}
	esperar(t, c, 1, avi, FaseHecho)
	ini, _ := os.Stat(c.Ruta(1))
	c.Encolar(Trabajo{FileID: 1, Entrada: avi, Duracion: 3})
	time.Sleep(200 * time.Millisecond)
	if e := c.Estado(1, avi); e.Fase != FaseHecho {
		t.Fatalf("with a valid artifact it must stay done: %+v", e)
	}
	if fin, _ := os.Stat(c.Ruta(1)); !fin.ModTime().Equal(ini.ModTime()) {
		t.Error("it was transcoded again")
	}
	// Changing the original's mtime invalidates the artifact.
	futuro := time.Now().Add(time.Hour)
	if err := os.Chtimes(avi, futuro, futuro); err != nil {
		t.Fatal(err)
	}
	if e := c.Estado(1, avi); e.Fase != FaseNinguno {
		t.Fatalf("should have been invalidated: %+v", e)
	}
	c.Encolar(Trabajo{FileID: 1, Entrada: avi, Duracion: 3})
	esperar(t, c, 1, avi, FaseHecho)
}

func TestEntradaInexistente(t *testing.T) {
	c, _, _ := nuevaCola(t)
	c.Encolar(Trabajo{FileID: 3, Entrada: "/no/existe.avi"})
	if e := esperar(t, c, 3, "/no/existe.avi", FaseError); e.Error == "" {
		t.Error("missing error message")
	}
}

func TestCancelarNoDejaTmp(t *testing.T) {
	c, dir, cancel := nuevaCola(t)
	avi := testmedia.AVI(t)
	c.Encolar(Trabajo{FileID: 5, Entrada: avi, Duracion: 3})
	time.Sleep(100 * time.Millisecond)
	cancel()
	c.Esperar()
	if m, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(m) != 0 {
		t.Errorf("temporary files left behind: %v", m)
	}
}

func TestHuerfanosAlIniciar(t *testing.T) {
	c, dir, _ := nuevaCola(t)
	huerfano := filepath.Join(dir, "9.mp4.tmp")
	if err := os.WriteFile(huerfano, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	c.Iniciar(ctx)
	cancel()
	if _, err := os.Stat(huerfano); !os.IsNotExist(err) {
		t.Error("the orphaned .tmp was not deleted")
	}
}

func TestAPurgar(t *testing.T) {
	t0 := time.Unix(1000, 0)
	arts := []Artefacto{{1, 40, t0}, {2, 40, t0.Add(time.Second)}, {3, 40, t0.Add(2 * time.Second)}}
	if got := aPurgar(arts, 100, 3); len(got) != 1 || got[0] != 1 {
		t.Errorf("purge: %v", got)
	}
	// The one just generated is never deleted even if it is the oldest.
	if got := aPurgar(arts, 50, 1); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Errorf("conservar: %v", got)
	}
	if got := aPurgar(arts, 0, 1); got != nil {
		t.Errorf("no limit: %v", got)
	}
}

func TestResumenCola(t *testing.T) {
	c := Nueva(Opciones{})
	if cur, n := c.Resumen(); cur != nil || n != 0 {
		t.Fatalf("empty queue: %v %d", cur, n)
	}
	c.cola = []Trabajo{{FileID: 2}}
	c.estado[1] = &entrada{fase: FaseEnCurso, pct: 40}
	cur, n := c.Resumen()
	if cur == nil || cur.FileID != 1 || cur.Porcentaje != 40 || n != 1 {
		t.Fatalf("summary = %v %d", cur, n)
	}
}
