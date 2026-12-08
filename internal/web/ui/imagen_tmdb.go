package ui

import "strings"

// URLImagenTMDB devuelve la URL local de una imagen de TMDB, o "" si ruta está vacía.
func URLImagenTMDB(tam, ruta string) string {
	if ruta == "" {
		return ""
	}
	return "/solicitar/img/" + tam + "/" + strings.TrimPrefix(ruta, "/")
}
