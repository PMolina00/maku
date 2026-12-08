package web

import (
	"net/http"
	"net/url"
)

// mismoOrigen rechaza los POST de otro origen: Origin (si viene) debe apuntar a este host y
// Sec-Fetch-Site no puede ser cross-site. Se suma a SameSite=Lax de la cookie de sesión.
func mismoOrigen(r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err == nil && u.Host == r.Host
	}
	return true
}
