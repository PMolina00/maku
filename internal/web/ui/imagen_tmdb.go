package ui

import "strings"

// URLImagenTMDB returns the local URL of a TMDB image, or "" if ruta is empty.
func URLImagenTMDB(tam, ruta string) string {
	if ruta == "" {
		return ""
	}
	return "/solicitar/img/" + tam + "/" + strings.TrimPrefix(ruta, "/")
}
