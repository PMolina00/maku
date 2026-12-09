//go:build !linux

package web

import "github.com/PMolina00/maku/internal/web/ui"

// medidoresSistema is not available outside Linux: the gauges do not appear.
func medidoresSistema() []ui.MedidorVista { return nil }
