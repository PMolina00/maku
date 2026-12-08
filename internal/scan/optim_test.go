package scan

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/testmedia"
)

type colaFalsa struct{ ch chan optim.Trabajo }

func (c colaFalsa) Encolar(t optim.Trabajo) { c.ch <- t }

// Tras un escaneo solo se encola el AVI (MPEG-4, SD) y no el MP4 H.264.
func TestEncolarOptimizablesTrasEscanear(t *testing.T) {
	_, ffprobe := testmedia.Herramientas(t)
	raiz := testmedia.DirTemp(t)
	for ruta, gen := range map[string]func(testing.TB) string{"Peli (2020)/Peli (2020).avi": testmedia.AVI, "Otra (2021)/Otra (2021).mp4": testmedia.MP4} {
		datos, err := os.ReadFile(gen(t))
		if err != nil {
			t.Fatal(err)
		}
		dst := filepath.Join(raiz, ruta)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dst, datos, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "o.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	cola := colaFalsa{make(chan optim.Trabajo, 4)}
	s := NuevoServicio(st, []string{raiz}, ffprobe, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.TrasPreparar(func(ctx context.Context) { _ = EncolarOptimizables(ctx, st, cola) })
	ctx, cancel := context.WithCancel(context.Background())
	s.Iniciar(ctx)
	t.Cleanup(func() { cancel(); s.Esperar() })
	s.Pedir()
	select {
	case tr := <-cola.ch:
		if filepath.Base(tr.Entrada) != "Peli (2020).avi" || tr.Duracion < 2 {
			t.Fatalf("trabajo inesperado: %+v", tr)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("no se encoló nada tras el escaneo")
	}
	select {
	case tr := <-cola.ch:
		t.Fatalf("no debía encolarse más: %+v", tr)
	case <-time.After(200 * time.Millisecond):
	}
}
