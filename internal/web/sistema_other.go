//go:build !linux

package web

import (
	"context"

	"github.com/PMolina00/maku/internal/web/ui"
)

// medidoresSistema is not available outside Linux: the gauges do not appear.
func medidoresSistema(context.Context) []ui.MedidorVista { return nil }
