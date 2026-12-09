package web

import (
	"net/http"
	"net/url"
)

// mismoOrigen rejects POSTs from another origin: Origin (if present) must point at this host and
// Sec-Fetch-Site must not be cross-site. This complements the session cookie's SameSite=Lax.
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
