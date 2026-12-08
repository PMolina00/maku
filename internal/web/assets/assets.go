// Package assets contiene los archivos estáticos embebidos en el binario.
package assets

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
)

// FS expone los archivos de la carpeta static.
//
//go:embed static
var FS embed.FS

// URLCSS es la URL del CSS propio con su hash de contenido (permite caché larga).
var URLCSS = func() string {
	b, _ := FS.ReadFile("static/maku.css")
	h := sha256.Sum256(b)
	return "/assets/maku.css?v=" + hex.EncodeToString(h[:4])
}()

// ruta devuelve la URL de un estático con su hash de contenido.
func ruta(nombre string) string {
	b, _ := FS.ReadFile("static/" + nombre)
	h := sha256.Sum256(b)
	return "/assets/" + nombre + "?v=" + hex.EncodeToString(h[:4])
}

// URLHls y URLPlayer son los scripts del reproductor (solo se cargan en /play).
var (
	URLHls       = ruta("vendor/hlsjs/hls.min.js")
	URLPlayer    = ruta("player.js")
	URLControles = ruta("controles.js") // controles propios (barra de tiempo, panel, atajos)
	URLSubs      = ruta("subs.js")      // módulo de subtítulos, importado bajo demanda por player.js
)

// URLAdmin es el script de actualización en vivo de /admin (solo se carga ahí).
var URLAdmin = ruta("admin.js")

// URLTema es el script del selector de tema; se carga síncrono en el <head> de todas las páginas.
var URLTema = ruta("tema.js")

// URLBuscar es el script de la búsqueda en vivo y el panel de sugerencias; se carga con defer en las páginas con sesión.
var URLBuscar = ruta("buscar.js")

// URLSolicitarJS es el script de la búsqueda en vivo de /solicitar; solo se carga desde esa página.
var URLSolicitarJS = ruta("solicitar.js")

// URLSolicitarCSS es la hoja de las tarjetas de Solicitar; solo se enlaza desde esa página.
var URLSolicitarCSS = ruta("solicitar.css")
