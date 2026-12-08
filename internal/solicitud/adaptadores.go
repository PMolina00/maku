package solicitud

import (
	"context"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// AgregadorTemporadas es un destino de series que puede pedir solo algunas temporadas.
type AgregadorTemporadas interface {
	AgregarTemporadas(ctx context.Context, tvdbID int64, temporadas []int) error
}

// Comprobaciones de compilación: los tipos reales cumplen las interfaces del servicio sin adaptadores.
var (
	_ Almacen   = (*store.Store)(nil)
	_ Catalogo  = (*meta.Cliente)(nil)
	_ Agregador = (*arr.Radarr)(nil)
	_ Agregador = (*arr.Sonarr)(nil)

	_ AgregadorTemporadas = (*arr.Sonarr)(nil)
)
