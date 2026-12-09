package ui

import (
	"context"
	"strings"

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

// textosJS are the strings the page scripts need, read by window.mkT (tema.js): the player
// page gets the "js.browse." keys (player, controls, subtitles); every other page gets the
// remaining "js." keys.
func textosJS(ctx context.Context, reproductor bool) map[string]string {
	if reproductor {
		return i18n.Prefijo(ctx, "js.browse.")
	}
	m := i18n.Prefijo(ctx, "js.")
	for k := range m {
		if strings.HasPrefix(k, "js.browse.") {
			delete(m, k)
		}
	}
	return m
}
