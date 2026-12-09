package web

import (
	"context"
	"testing"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/web/ui"
)

// The request texts follow the locale; the stored status values and CSS classes do not change.
func TestSolicitudesEnEspanol(t *testing.T) {
	ctx := i18n.ConLocale(context.Background(), i18n.ES)
	v := ui.NuevaSolicitudVista(ctx, "X", 2001, "show", "pendiente", "", 0, 0, false)
	if v.Estado != "Pendiente" || v.Tipo != "Serie" {
		t.Errorf("estado/tipo = %q/%q", v.Estado, v.Tipo)
	}
	if got := ui.TextoTemporadas(ctx, "show", []int{1, 2, 0}); got != "Temporadas 1, 2 y especiales" {
		t.Errorf("temporadas = %q", got)
	}
	if got := ui.TextoTemporadas(ctx, "show", nil); got != "Serie completa" {
		t.Errorf("serie completa = %q", got)
	}
}
