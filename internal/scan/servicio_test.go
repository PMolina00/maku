package scan

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func logDescarte() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func esperarCanal(t *testing.T, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(10 * time.Second):
		t.Fatal("timed out waiting")
	}
}

func TestServicioEscaneaYGuarda(t *testing.T) {
	st, raiz := montar(t)
	s := NuevoServicio(st, []string{raiz}, "/no/existe/ffprobe", logDescarte())
	real, fin := s.correr, make(chan struct{})
	s.correr = func(ctx context.Context) (Resumen, int, error) {
		defer close(fin)
		return real(ctx)
	}
	ctx, cancelar := context.WithCancel(context.Background())
	s.Iniciar(ctx)
	s.Pedir()
	esperarCanal(t, fin)
	cancelar()
	s.Esperar()
	if n := cuenta(t, st, "file"); n != 3 {
		t.Fatalf("files in the database: %d, want 3", n)
	}
}

func TestServicioNoSolapaEscaneos(t *testing.T) {
	s := NuevoServicio(nil, nil, "", logDescarte())
	var activos, maximo, total atomic.Int32
	entra, libera := make(chan struct{}), make(chan struct{})
	s.correr = func(context.Context) (Resumen, int, error) {
		n := activos.Add(1)
		if n > maximo.Load() {
			maximo.Store(n)
		}
		total.Add(1)
		entra <- struct{}{}
		<-libera
		activos.Add(-1)
		return Resumen{}, 0, nil
	}
	ctx, cancelar := context.WithCancel(context.Background())
	s.Iniciar(ctx)
	s.Pedir()
	esperarCanal(t, entra)
	for i := 0; i < 5; i++ {
		s.Pedir() // with one running, only one stays pending
	}
	libera <- struct{}{}
	esperarCanal(t, entra) // the pending one starts after the first finishes
	libera <- struct{}{}
	cancelar()
	s.Esperar()
	if maximo.Load() != 1 || total.Load() != 2 {
		t.Fatalf("max concurrency %d, runs %d; want 1 and 2", maximo.Load(), total.Load())
	}
}

func TestServicioSeDetieneAlCancelar(t *testing.T) {
	s := NuevoServicio(nil, nil, "", logDescarte())
	ctx, cancelar := context.WithCancel(context.Background())
	s.Iniciar(ctx)
	cancelar()
	esperarCanal(t, s.hecho)
}

// A cycle whose files could not be probed (here: ffprobe does not exist) must report errors,
// never "errores=0".
func TestServicioCuentaFallosDeSondeo(t *testing.T) {
	st, raiz := montar(t)
	s := NuevoServicio(st, []string{raiz}, "/no/existe/ffprobe", logDescarte())
	r, _, err := s.correr(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if r.Errores != 3 {
		t.Fatalf("errors in the cycle: %d, want 3 (one per file that failed to probe)", r.Errores)
	}
}
