package web

import (
	"context"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/web/ui"
)

const (
	ttlDestacados         = 6 * time.Hour
	topeDestacados        = 3 * time.Second // por llamada a TMDB
	esperaFalloDestacados = 2 * time.Minute // tras un fallo, no se reintenta antes
	maxDestacados         = 10
	tituloPelis           = "Películas en tendencia"
	tituloSeries          = "Series en tendencia"
)

// destacados guarda en memoria las tendencias de TMDB hasta que vence el TTL.
// Nunca hay más de una llamada a TMDB en vuelo y el candado no se mantiene durante ella.
type destacados struct {
	d           Deps
	ahora       func() time.Time
	tope        time.Duration
	esperaFallo time.Duration

	mu        sync.Mutex
	datos     []meta.Resultado
	vence     time.Time
	reintento time.Time     // tras un fallo, antes de este instante no se llama a TMDB
	enVuelo   chan struct{} // no nil mientras hay una llamada; se cierra al terminar
}

func nuevosDestacados(d Deps) *destacados {
	return &destacados{d: d, ahora: time.Now, tope: topeDestacados, esperaFallo: esperaFalloDestacados}
}

// tendencias devuelve las tendencias cacheadas o las pide a TMDB. Si hay una llamada en vuelo,
// devuelve lo último conocido o, si no hay nada, espera a esa llamada (como mucho su tope).
// Tras un fallo devuelve lo último conocido (o nada) sin reintentar durante esperaFallo.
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

	// La llamada no depende de que siga abierta la visita que la lanzó: otras pueden estar esperándola.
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

// filas devuelve las filas de películas y series en tendencia, sin lo que ya está o está solicitado.
// Ante cualquier error lo registra y devuelve cero filas (o, si TMDB falla, lo último conocido).
func (c *destacados) filas(ctx context.Context) []ui.FilaSolicitar {
	if c.d.TMDB == nil {
		return nil
	}
	rs, err := c.tendencias(ctx)
	if err != nil {
		c.d.Logger.Error("destacados: tendencias", "err", err)
		if rs == nil {
			return nil
		}
	}
	pelis := ui.FilaSolicitar{Titulo: tituloPelis}
	series := ui.FilaSolicitar{Titulo: tituloSeries}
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
			c.d.Logger.Error("destacados: exclusiones", "err", err)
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
