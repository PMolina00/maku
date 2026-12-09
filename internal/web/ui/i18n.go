package ui

import (
	"context"

	"github.com/PMolina00/maku/internal/i18n"
)

// tr translates key into the locale of the request (see internal/i18n).
func tr(ctx context.Context, key string, args ...any) string {
	return i18n.T(ctx, key, args...)
}

// trN translates a count-dependent message (key.one / key.other).
func trN(ctx context.Context, key string, n int, args ...any) string {
	return i18n.N(ctx, key, n, args...)
}

// idiomaDe is the value of <html lang>.
func idiomaDe(ctx context.Context) string {
	return string(i18n.De(ctx))
}

// textosJS are the strings the page scripts need, read by window.mkT (tema.js).
func textosJS(ctx context.Context) map[string]string {
	return i18n.Prefijo(ctx, "js.")
}
