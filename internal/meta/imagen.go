package meta

import (
	"context"
	"strings"
)

// DescargarImagen baja BaseImg/<tam>/<ruta> a dest (atómico, tope 5 MB).
func (c *Cliente) DescargarImagen(ctx context.Context, tam, ruta, dest string) error {
	return c.descargar(ctx, tam, "/"+strings.TrimPrefix(ruta, "/"), dest)
}
