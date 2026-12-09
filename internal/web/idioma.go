package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/web/ui"
)

// cookieIdioma stores the language the visitor chose with the switcher.
const cookieIdioma = "maku_idioma"

// localeDe picks the UI language: the switcher cookie if it names a known locale, else
// Accept-Language, else English.
func localeDe(r *http.Request) i18n.Locale {
	if c, err := r.Cookie(cookieIdioma); err == nil {
		if l, ok := i18n.Parse(c.Value); ok {
			return l
		}
	}
	return i18n.DeAcceptLanguage(r.Header.Get("Accept-Language"))
}

// conIdioma puts the request's locale and path in the context so templates can translate
// and the language switcher can come back to the same page.
func conIdioma(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := i18n.ConLocale(r.Context(), localeDe(r))
		ctx = ui.ConRuta(ctx, destinoLocal(r.URL.RequestURI()))
		w.Header().Add("Vary", "Accept-Language, Cookie")
		h.ServeHTTP(w, r.WithContext(ctx))
	})
}

// destinoLocal returns s if it is a path on this server, and "/" otherwise, so the switcher
// can never redirect to another site ("//host", "/\host", "https://host").
func destinoLocal(s string) string {
	if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, "//") || strings.ContainsAny(s, "\\\r\n") {
		return "/"
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "" || u.Host != "" {
		return "/"
	}
	return s
}

// registrarIdioma serves POST /idioma: it stores the chosen language in a cookie and goes
// back to the page the form came from. It works with or without a session.
func registrarIdioma(mux *http.ServeMux) {
	mux.HandleFunc("POST /idioma", func(w http.ResponseWriter, r *http.Request) {
		if !mismoOrigen(r) {
			http.Error(w, i18n.T(r.Context(), "browse.http.origin"), http.StatusForbidden)
			return
		}
		l, ok := i18n.Parse(r.FormValue("lang"))
		if !ok {
			http.Error(w, i18n.T(r.Context(), "browse.http.invalid_form"), http.StatusBadRequest)
			return
		}
		http.SetCookie(w, &http.Cookie{
			Name: cookieIdioma, Value: string(l), Path: "/", MaxAge: 365 * 24 * 3600,
			HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
		http.Redirect(w, r, destinoLocal(r.FormValue("volver")), http.StatusSeeOther)
	})
}
