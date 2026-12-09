// Package assets holds the static files embedded in the binary.
package assets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
)

// FS exposes the files in the static folder.
//
//go:embed static
var FS embed.FS

// URLCSS is the URL of the app's CSS with its content hash (allows long caching).
var URLCSS = func() string {
	b, _ := FS.ReadFile("static/maku.css")
	h := sha256.Sum256(b)
	return "/assets/maku.css?v=" + hex.EncodeToString(h[:4])
}()

// ruta returns the URL of a static file with its content hash.
func ruta(nombre string) string {
	b, _ := FS.ReadFile("static/" + nombre)
	h := sha256.Sum256(b)
	return "/assets/" + nombre + "?v=" + hex.EncodeToString(h[:4])
}

// URLHls and URLPlayer are the player scripts (loaded only on /play).
var (
	URLHls       = ruta("vendor/hlsjs/hls.min.js")
	URLPlayer    = ruta("player.js")
	URLControles = ruta("controles.js") // own controls (seek bar, panel, shortcuts)
	URLSubs      = ruta("subs.js")      // módulo de subtítulos, importado bajo demanda por player.js
)

// URLAdmin is the live-update script for /admin (loaded only there).
var URLAdmin = ruta("admin.js")

// URLTema is the theme selector script; it loads synchronously in the <head> of every page.
var URLTema = ruta("tema.js")

// URLBuscar is the live search and suggestions panel script; it loads with defer on pages with a session.
var URLBuscar = ruta("buscar.js")

// URLSolicitarJS is the live search script for /solicitar; it loads only from that page.
var URLSolicitarJS = ruta("solicitar.js")

// URLSolicitarCSS is the stylesheet for the Solicitar cards; it is linked only from that page.
var URLSolicitarCSS = ruta("solicitar.css")
