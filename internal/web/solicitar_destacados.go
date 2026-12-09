package web

import (
	"context"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/web/ui"
)

const (
	ttlDestacados         = 6 * time.Hour
	topeDestacados        = 3 * time.Second // per TMDB call
	esperaFalloDestacados = 2 * time.Minute // after a failure, no retry before this
	maxDestacados         = 10
)

// destacados keeps TMDB trending in memory until the TTL expires.
// There is never more than one TMDB call in flight and the lock is not held during it.
type destacados struct {
	d           Deps
	ahora       func() time.Time
	tope        time.Duration
	esperaFallo time.Duration

	mu        sync.Mutex
	datos     []meta.Resultado
	vence     time.Time
	reintento time.Time     // tras un fallo, antes de este instante no se llama a TMDB
	enVuelo   chan struct{} // non-nil while a call is in flight; closed when it ends
}

func nuevosDestacados(d Deps) *destacados {
	return &destacados{d: d, ahora: time.Now, tope: topeDestacados, esperaFallo: esperaFalloDestacados}
}

// tendencias returns the cached trending items or fetches them from TMDB. If a call is in flight,
// it returns the last known value or, if there is none, waits for that call (at most its limit).
// After a failure it returns the last known value (or nothing) without retrying during esperaFallo.
func (c *destacados) tendencias(ctx context.Context) ([]meta.Resultado, error) {
	c.mu.Lock()
	ahora := c.ahora()
	if (c.datos != nil && ahora.Before(c.vence)) || ahora.Before(c.reintento) {
		rs := c.datos
		c.mu.Unlock()
		return rs, nil
	}
	if listo := c.enVuelo; listo != nil {
		rs := c.datos
		c.mu.Unlock()
		if rs != nil {
			return rs, nil
		}
		select {
		case <-listo:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		return c.datos, nil
	}
	listo := make(chan struct{})
	c.enVuelo = listo
	c.mu.Unlock()

	// The call does not depend on the visit that started it staying open: others may be waiting for it.
	cctx, cancelar := context.WithTimeout(context.WithoutCancel(ctx), c.tope)
	rs, err := c.d.TMDB.Tendencias(cctx)
	cancelar()

	c.mu.Lock()
	defer c.mu.Unlock()
	c.enVuelo = nil
	close(listo)
	if err != nil {
		c.reintento = c.ahora().Add(c.esperaFallo)
		return c.datos, err
	}
	if rs == nil {
		rs = []meta.Resultado{}
	}
	c.datos, c.vence = rs, c.ahora().Add(ttlDestacados)
	return rs, nil
}

// filas returns the trending movie and series rows, excluding what is already available or requested.
// On any error it logs it and returns zero rows (or, if TMDB fails, the last known value).
func (c *destacados) filas(ctx context.Context) []ui.FilaSolicitar {
	if c.d.TMDB == nil {
		return nil
	}
	rs, err := c.tendencias(ctx)
	if err != nil {
		c.d.Logger.Error("featured: trending", "err", err)
		if rs == nil {
			return nil
		}
	}
	pelis := ui.FilaSolicitar{Titulo: i18n.T(ctx, "requests.featured.movies")}
	series := ui.FilaSolicitar{Titulo: i18n.T(ctx, "requests.featured.series")}
	for _, x := range rs {
		fila := &pelis
		if x.Kind == "show" {
			fila = &series
		} else if x.Kind != "movie" {
			continue
		}
		if len(fila.Resultados) >= maxDestacados {
			continue
		}
		s, err := situacionSolicitar(c.d, x.Kind, x.ID)
		if err != nil {
			c.d.Logger.Error("featured: exclusions", "err", err)
			return nil
		}
		if s.Situacion == ui.YaEsta || s.Situacion == ui.YaSolicitada {
			continue
		}
		s.Titulo, s.Anio, s.Sinopsis, s.Poster = x.Titulo, x.Anio, x.Sinopsis, x.Poster
		fila.Resultados = append(fila.Resultados, s)
	}
	var filas []ui.FilaSolicitar
	for _, f := range []ui.FilaSolicitar{pelis, series} {
		if len(f.Resultados) > 0 {
			filas = append(filas, f)
		}
	}
	return filas
}
