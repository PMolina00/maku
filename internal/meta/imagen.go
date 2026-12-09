package meta

import (
	"context"
	"strings"
)

// DescargarImagen downloads BaseImg/<tam>/<ruta> to dest (atomic, capped at 5 MB).
func (c *Cliente) DescargarImagen(ctx context.Context, tam, ruta, dest string) error {
	return c.descargar(ctx, tam, "/"+strings.TrimPrefix(ruta, "/"), dest)
}
