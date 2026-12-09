package meta

import (
	"context"
	"net/url"
)

// Tendencias returns the movies and series trending this week on TMDB (up to 20, excluding people).
func (c *Cliente) Tendencias(ctx context.Context) ([]Resultado, error) {
	cuerpo, err := c.get(ctx, "/3/trending/all/week", url.Values{"language": {c.Idioma}})
	if err != nil {
		return nil, err
	}
	return resultadosDe(cuerpo, "trending")
}
