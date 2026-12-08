package scan

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/PMolina00/maku/internal/store"
)

// Servicio lanza escaneos (recorrer, preparar rápido y extraer subtítulos) en una goroutine
// propia, sin que nunca coincidan dos a la vez.
type Servicio struct {
	pedido    chan struct{} // capacidad 1: como mucho un escaneo pendiente
	hecho     chan struct{} // se cierra cuando la goroutine termina
	log       *slog.Logger
	correr    func(ctx context.Context) (Resumen, int, error)
	subs      *OpcionesSubs
	rastro    *rastro
	trasEsc   func(ctx context.Context)
	trasPrep  func(ctx context.Context)
	escanear  func(ctx context.Context) (Resumen, error)
	preparar  func(ctx context.Context) (int, error)
	subtitulo func(ctx context.Context) error
}

// NuevoServicio crea el servicio; no hace nada hasta llamar a Iniciar.
func NuevoServicio(st *store.Store, raices []string, ffprobe string, log *slog.Logger) *Servicio {
	s := &Servicio{pedido: make(chan struct{}, 1), hecho: make(chan struct{}), log: log, rastro: &rastro{raices: raices}}
	s.escanear = func(ctx context.Context) (Resumen, error) { return Escanear(ctx, st, raices) }
	s.preparar = func(ctx context.Context) (int, error) {
		n, _, err := preparar(ctx, st, ffprobe, s.rastro)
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

// ciclo recorre el árbol, prepara rápido todos los archivos y después extrae subtítulos.
// TrasEscanear corre en paralelo con la preparación; TrasPreparar al terminar la fase rápida.
func (s *Servicio) ciclo(ctx context.Context) (Resumen, int, error) {
	r, err := s.escanear(ctx)
	if err != nil {
		return r, 0, fmt.Errorf("escaneando la biblioteca: %w", err)
	}
	s.rastro.resumen(r)
	var wg sync.WaitGroup
	defer wg.Wait() // el ciclo no termina hasta que acaben los metadatos
	if s.trasEsc != nil {
		wg.Add(1)
		go func() { defer wg.Done(); s.trasEsc(ctx) }()
	}
	prep, err := s.preparar(ctx)
	if err != nil {
		return r, prep, fmt.Errorf("preparando archivos: %w", err)
	}
	if s.trasPrep != nil {
		s.trasPrep(ctx)
	}
	if err := s.subtitulo(ctx); err != nil {
		return r, prep, fmt.Errorf("extrayendo subtítulos: %w", err)
	}
	return r, prep, nil
}

// ConSubs activa la extracción de subtítulos y fuentes (fase lenta); llamar antes de Iniciar.
func (s *Servicio) ConSubs(o OpcionesSubs) { s.subs = &o }

// TrasEscanear registra una función que se ejecuta en una goroutine aparte justo después de
// recorrer el árbol (los títulos ya existen), en paralelo con la preparación; llamar antes de Iniciar.
func (s *Servicio) TrasEscanear(f func(ctx context.Context)) { s.trasEsc = f }

// TrasPreparar registra una función que se ejecuta al terminar la fase rápida de preparación
// (ya hay streams), antes de la extracción de subtítulos; llamar antes de Iniciar.
func (s *Servicio) TrasPreparar(f func(ctx context.Context)) { s.trasPrep = f }

// Estado devuelve una foto del ciclo en curso o del último terminado; seguro entre goroutines.
func (s *Servicio) Estado() Estado { return s.rastro.foto() }

// Iniciar arranca la goroutine del servicio; termina al cancelarse ctx.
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
				s.log.Error("escaneo fallido", "error", err)
				continue
			}
			s.log.Info("escaneo terminado", "nuevos", r.Nuevos, "actualizados", r.Actualizados,
				"borrados", r.Borrados, "errores", r.Errores, "sin_clasificar", r.SinClasificar, "preparados", prep)
		}
	}()
}

// Pedir solicita un escaneo sin bloquear. Si ya hay uno en curso queda uno
// pendiente (las peticiones de más se funden con él).
func (s *Servicio) Pedir() {
	select {
	case s.pedido <- struct{}{}:
	default:
	}
}

// Esperar bloquea hasta que la goroutine ha terminado (tras cancelar el ctx).
func (s *Servicio) Esperar() { <-s.hecho }
