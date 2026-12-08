package scan

import (
	"context"
	"fmt"

	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/store"
)

// Encolador es lo que necesita EncolarOptimizables de la cola de optimización.
type Encolador interface{ Encolar(optim.Trabajo) }

// altoMaxAuto es el alto máximo (SD) de lo que se optimiza solo; lo HD queda para la petición manual.
const altoMaxAuto = 576

// decodificables son los códecs de vídeo que algún navegador decodifica (no se optimizan solos).
var decodificables = map[string]bool{"h264": true, "hevc": true, "av1": true, "vp9": true, "vp8": true}

// EncolarOptimizables encola los archivos preparados cuyo vídeo ningún navegador decodifica y que son SD
// (alto desconocido = 0 no se encola solo: podría ser HD). Encolar es idempotente, así que repetirlo es inocuo.
func EncolarOptimizables(ctx context.Context, st *store.Store, c Encolador) error {
	vs, err := st.VideosPreparados()
	if err != nil {
		return fmt.Errorf("optimizar: %w", err)
	}
	for _, v := range vs {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !decodificables[v.Codec] && v.Height > 0 && v.Height <= altoMaxAuto {
			c.Encolar(optim.Trabajo{FileID: v.FileID, Entrada: v.Path, Duracion: v.Duration})
		}
	}
	return nil
}
