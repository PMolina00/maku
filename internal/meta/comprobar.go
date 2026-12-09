package meta

import (
	"context"
	"net/url"
)

// Comprobar verifies the connection and the key with GET /3/configuration; it returns nil if TMDB answers 200.
func (c *Cliente) Comprobar(ctx context.Context) error {
	_, err := c.get(ctx, "/3/configuration", url.Values{})
	return err
}
