//go:build !linux

package web

import "github.com/PMolina00/maku/internal/web/ui"

// medidoresSistema no está disponible fuera de Linux: los medidores no aparecen.
func medidoresSistema() []ui.MedidorVista { return nil }
