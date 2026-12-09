package web

import (
	"net/http"
	"net/url"

	"github.com/PMolina00/maku/internal/i18n"
)

// conOrigen applies the Origin / Sec-Fetch-Site check to every state-changing request (any
// method other than GET, HEAD or OPTIONS), so no endpoint depends on remembering to call
// mismoOrigen itself. Requests without those headers (curl, webhooks) pass.
func conOrigen(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if !mismoOrigen(r) {
				http.Error(w, i18n.T(r.Context(), "browse.http.origin"), http.StatusForbidden)
				return
			}
		}
		h.ServeHTTP(w, r)
	})
}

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
