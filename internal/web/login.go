package web

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

const cookieSesion = "maku_sesion"

func mostrarLogin(w http.ResponseWriter, r *http.Request, estado int, mensaje string) {
	pintar(w, r, estado, ui.Login(assets.URLCSS, mensaje))
}

// registrarAuth adds the login/logout routes.
func registrarAuth(mux *http.ServeMux, a *auth.Auth) {
	if a != nil {
		_ = a.Sembrar() // no-op if accounts already exist; guarantees admin can sign in
	}
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { mostrarLogin(w, r, http.StatusOK, "") })
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if !a.PermitirIntento(ip) {
			mostrarLogin(w, r, http.StatusTooManyRequests, i18n.T(r.Context(), "browse.login.too_many"))
			return
		}
		cuenta, ok := a.VerificarCuenta(r.FormValue("usuario"), r.FormValue("clave"))
		if !ok {
			mostrarLogin(w, r, http.StatusUnauthorized, i18n.T(r.Context(), "browse.login.incorrect"))
			return
		}
		token, err := a.NuevaSesionDe(cuenta.ID)
		if err != nil {
			http.Error(w, i18n.T(r.Context(), "browse.http.internal"), http.StatusInternalServerError)
			return
		}
		fijarSiUnico(a, token, cuenta.ID, 0)
		ponerCookie(w, r, token, time.Now().Add(auth.DuracionSesion), int(auth.DuracionSesion/time.Second))
		http.Redirect(w, r, "/", http.StatusSeeOther)
	})
	mux.HandleFunc("POST /logout", func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieSesion); err == nil {
			_ = a.CerrarSesion(c.Value)
		}
		ponerCookie(w, r, "", time.Unix(0, 0), -1)
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}

func ponerCookie(w http.ResponseWriter, r *http.Request, valor string, exp time.Time, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name: cookieSesion, Value: valor, Path: "/", Expires: exp, MaxAge: maxAge,
		HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: r.TLS != nil,
	})
}

// tieneSesion reports whether the request carries a valid session cookie.
func tieneSesion(a *auth.Auth, r *http.Request) bool {
	c, err := r.Cookie(cookieSesion)
	return err == nil && a != nil && a.Valida(c.Value)
}

// fijarSiUnico returns the account's profiles and the active profile; if there is no
// active profile and the account has a single profile, it sets it on the session.
func fijarSiUnico(a *auth.Auth, token string, cuentaID, activo int64) ([]store.Perfil, int64) {
	ps, err := a.PerfilesDe(cuentaID)
	if err != nil {
		return nil, activo
	}
	if activo == 0 && len(ps) == 1 && a.FijarPerfil(token, ps[0].ID) == nil {
		activo = ps[0].ID
	}
	return ps, activo
}

// sinPerfil lists the routes served even when the session has no active profile.
func sinPerfil(p string) bool {
	return p == "/perfiles" || p == "/logout" ||
		strings.HasPrefix(p, "/perfiles/") || strings.HasPrefix(p, "/api/")
}

// exigirSesion redirects to /login every route except /healthz, /login and /assets/*
// if the request has no valid session. /file/* passes: its handler requires a session or token.
func exigirSesion(a *auth.Auth, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/healthz" || p == "/login" || p == "/idioma" || strings.HasPrefix(p, "/assets/") || strings.HasPrefix(p, "/file/") {
			siguiente.ServeHTTP(w, r)
			return
		}
		if c, err := r.Cookie(cookieSesion); err == nil && a != nil {
			if cuenta, perfil, ok := a.Sesion(c.Value); ok {
				ps, activo := fijarSiUnico(a, c.Value, cuenta.ID, perfil)
				if activo == 0 && !sinPerfil(p) {
					http.Redirect(w, r, "/perfiles", http.StatusSeeOther)
					return
				}
				v := visitanteDeCuenta(cuenta)
				for _, pf := range ps {
					if pf.ID == activo {
						v.Perfil, v.Color = pf.Nombre, pf.Color
					}
				}
				r = conCuenta(r, cuenta, activo)
				r = r.WithContext(ui.ConVisitante(r.Context(), v))
				siguiente.ServeHTTP(w, r)
				return
			}
		}
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})
}
