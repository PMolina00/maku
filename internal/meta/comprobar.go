package meta

import (
	"context"
	"net/url"
)

// Comprobar verifica la conexión y la clave con GET /3/configuration; devuelve nil si TMDB responde 200.
func (c *Cliente) Comprobar(ctx context.Context) error {
	_, err := c.get(ctx, "/3/configuration", url.Values{})
	return err
}
