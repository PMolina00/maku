package web

import (
	"context"
	"testing"

	"github.com/PMolina00/maku/internal/i18n"
)

func TestValidarAltaEspanol(t *testing.T) {
	if got := validarAlta(context.Background(), "ab", "x", "usuario"); got != "The username must be between 3 and 32 characters." {
		t.Errorf("en = %q", got)
	}
	ctx := i18n.ConLocale(context.Background(), i18n.ES)
	if got := validarAlta(ctx, "ab", "x", "usuario"); got != "El usuario debe tener entre 3 y 32 caracteres: corregilo." {
		t.Errorf("es = %q", got)
	}
}
