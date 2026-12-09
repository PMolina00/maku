package solicitud

import (
	"context"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// AgregadorTemporadas is a series target that can request only some seasons.
type AgregadorTemporadas interface {
	AgregarTemporadas(ctx context.Context, tvdbID int64, temporadas []int) error
}

// Compile-time checks: the real types satisfy the service interfaces without adapters.
var (
	_ Almacen   = (*store.Store)(nil)
	_ Catalogo  = (*meta.Cliente)(nil)
	_ Agregador = (*arr.Radarr)(nil)
	_ Agregador = (*arr.Sonarr)(nil)

	_ AgregadorTemporadas = (*arr.Sonarr)(nil)
)
