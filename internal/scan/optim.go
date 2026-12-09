package scan

import (
	"context"
	"fmt"

	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/store"
)

// Encolador is what EncolarOptimizables needs from the optimisation queue.
type Encolador interface{ Encolar(optim.Trabajo) }

// altoMaxAuto is the maximum height (SD) optimised automatically; HD is left to manual requests.
const altoMaxAuto = 576

// decodificables are the video codecs some browser can decode (not optimised automatically).
var decodificables = map[string]bool{"h264": true, "hevc": true, "av1": true, "vp9": true, "vp8": true}

// EncolarOptimizables enqueues prepared files whose video no browser can decode and that are SD
// (unknown height = 0 is not enqueued automatically: it could be HD). Enqueueing is idempotent, so repeating it is harmless.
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
