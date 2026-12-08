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
		t.Fatal("tiempo agotado esperando")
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
		t.Fatalf("files en la base: %d, quería 3", n)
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
		s.Pedir() // con uno en curso solo queda uno pendiente
	}
	libera <- struct{}{}
	esperarCanal(t, entra) // el pendiente arranca tras terminar el primero
	libera <- struct{}{}
	cancelar()
	s.Esperar()
	if maximo.Load() != 1 || total.Load() != 2 {
		t.Fatalf("concurrencia máxima %d, ejecuciones %d; quería 1 y 2", maximo.Load(), total.Load())
	}
}

func TestServicioSeDetieneAlCancelar(t *testing.T) {
	s := NuevoServicio(nil, nil, "", logDescarte())
	ctx, cancelar := context.WithCancel(context.Background())
	s.Iniciar(ctx)
	cancelar()
	esperarCanal(t, s.hecho)
}
