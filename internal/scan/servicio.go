package scan

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/PMolina00/maku/internal/store"
)

// Servicio runs scans (walk, fast prepare and subtitle extraction) in its own goroutine,
// never letting two overlap.
type Servicio struct {
	pedido    chan struct{} // capacity 1: at most one pending scan
	hecho     chan struct{} // closed when the goroutine ends
	log       *slog.Logger
	correr    func(ctx context.Context) (Resumen, int, error)
	subs      *OpcionesSubs
	rastro    *rastro
	prepErr   int // files that failed to probe or index in the current cycle
	trasEsc   func(ctx context.Context)
	trasPrep  func(ctx context.Context)
	escanear  func(ctx context.Context) (Resumen, error)
	preparar  func(ctx context.Context) (int, error)
	subtitulo func(ctx context.Context) error
}

// NuevoServicio creates the service; it does nothing until Iniciar is called.
func NuevoServicio(st *store.Store, raices []string, ffprobe string, log *slog.Logger) *Servicio {
	s := &Servicio{pedido: make(chan struct{}, 1), hecho: make(chan struct{}), log: log, rastro: &rastro{raices: raices}}
	s.escanear = func(ctx context.Context) (Resumen, error) { return Escanear(ctx, st, raices) }
	s.preparar = func(ctx context.Context) (int, error) {
		n, errs, err := preparar(ctx, st, ffprobe, s.rastro)
		s.prepErr += errs
		return n, err
	}
	s.subtitulo = func(ctx context.Context) error {
		if s.subs == nil {
			return nil
		}
		_, err := extraerTodos(ctx, st, s.subs, s.rastro)
		return err
	}
	s.correr = s.ciclo
	return s
}

// ciclo walks the tree, fast-prepares all files and then extracts subtitles.
// TrasEscanear runs in parallel with preparation; TrasPreparar when the fast phase ends.
func (s *Servicio) ciclo(ctx context.Context) (Resumen, int, error) {
	s.prepErr = 0
	r, err := s.escanear(ctx)
	if err != nil {
		return r, 0, fmt.Errorf("scanning the library: %w", err)
	}
	s.rastro.resumen(r)
	var wg sync.WaitGroup
	defer wg.Wait() // the cycle does not end until the metadata work finishes
	if s.trasEsc != nil {
		wg.Add(1)
		go func() { defer wg.Done(); s.trasEsc(ctx) }()
	}
	prep, err := s.preparar(ctx)
	// Probe and index failures count as scan errors: a cycle must not report zero errors when
	// files could not be probed (e.g. a missing or broken ffprobe).
	r.Errores += s.prepErr
	if err != nil {
		return r, prep, fmt.Errorf("preparing files: %w", err)
	}
	if s.trasPrep != nil {
		s.trasPrep(ctx)
	}
	if err := s.subtitulo(ctx); err != nil {
		return r, prep, fmt.Errorf("extracting subtitles: %w", err)
	}
	return r, prep, nil
}

// ConSubs enables subtitle and font extraction (slow phase); call before Iniciar.
func (s *Servicio) ConSubs(o OpcionesSubs) { s.subs = &o }

// TrasEscanear registers a function that runs in a separate goroutine right after the tree
// walk (titles already exist), in parallel with preparation; call before Iniciar.
func (s *Servicio) TrasEscanear(f func(ctx context.Context)) { s.trasEsc = f }

// TrasPreparar registers a function that runs when the fast preparation phase ends
// (streams exist), before subtitle extraction; call before Iniciar.
func (s *Servicio) TrasPreparar(f func(ctx context.Context)) { s.trasPrep = f }

// Estado returns a snapshot of the running or last finished cycle; safe across goroutines.
func (s *Servicio) Estado() Estado { return s.rastro.foto() }

// Iniciar starts the service goroutine; it ends when ctx is cancelled.
func (s *Servicio) Iniciar(ctx context.Context) {
	go func() {
		defer close(s.hecho)
		for {
			select {
			case <-ctx.Done():
				return
			case <-s.pedido:
			}
			s.rastro.inicioCiclo()
			r, prep, err := s.correr(ctx)
			s.rastro.finCiclo()
			if err != nil {
				s.log.Error("scan failed", "error", err)
				continue
			}
			s.log.Info("scan finished", "nuevos", r.Nuevos, "actualizados", r.Actualizados,
				"borrados", r.Borrados, "errores", r.Errores, "sin_clasificar", r.SinClasificar, "preparados", prep)
		}
	}()
}

// Pedir requests a scan without blocking. If one is already running, one more is
// left pending (extra requests merge into it).
func (s *Servicio) Pedir() {
	select {
	case s.pedido <- struct{}{}:
	default:
	}
}

// Esperar blocks until the goroutine has finished (after ctx is cancelled).
func (s *Servicio) Esperar() { <-s.hecho }
