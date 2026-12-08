package meta

import (
	"context"
	"net/url"
)

// Tendencias devuelve las películas y series en tendencia esta semana en TMDB (hasta 20, sin personas).
func (c *Cliente) Tendencias(ctx context.Context) ([]Resultado, error) {
	cuerpo, err := c.get(ctx, "/3/trending/all/week", url.Values{"language": {c.Idioma}})
	if err != nil {
		return nil, err
	}
	return resultadosDe(cuerpo, "las tendencias")
}
