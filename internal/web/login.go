package web

import (
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

const cookieSesion = "maku_sesion"

func mostrarLogin(w http.ResponseWriter, r *http.Request, estado int, mensaje string) {
	pintar(w, r, estado, ui.Login(assets.URLCSS, mensaje))
}

// registrarAuth añade las rutas de login/logout.
func registrarAuth(mux *http.ServeMux, a *auth.Auth) {
	if a != nil {
		_ = a.Sembrar() // no-op si ya hay cuentas; garantiza que admin pueda entrar
	}
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, r *http.Request) { mostrarLogin(w, r, http.StatusOK, "") })
	mux.HandleFunc("POST /login", func(w http.ResponseWriter, r *http.Request) {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		if !a.PermitirIntento(ip) {
			mostrarLogin(w, r, http.StatusTooManyRequests, "Demasiados intentos; esperá un minuto.")
			return
		}
		cuenta, ok := a.VerificarCuenta(r.FormValue("usuario"), r.FormValue("clave"))
		if !ok {
			mostrarLogin(w, r, http.StatusUnauthorized, "Usuario o contraseña incorrectos.")
			return
		}
		token, err := a.NuevaSesionDe(cuenta.ID)
		if err != nil {
			http.Error(w, "error interno", http.StatusInternalServerError)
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

// tieneSesion indica si la petición trae una cookie de sesión válida.
func tieneSesion(a *auth.Auth, r *http.Request) bool {
	c, err := r.Cookie(cookieSesion)
	return err == nil && a != nil && a.Valida(c.Value)
}

// fijarSiUnico devuelve los perfiles de la cuenta y el perfil activo; si no hay
// activo y la cuenta tiene un solo perfil, lo fija en la sesión.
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

// sinPerfil indica las rutas que se sirven aunque la sesión no tenga perfil activo.
func sinPerfil(p string) bool {
	return p == "/perfiles" || p == "/logout" ||
		strings.HasPrefix(p, "/perfiles/") || strings.HasPrefix(p, "/api/")
}

// exigirSesion redirige a /login toda ruta salvo /healthz, /login y /assets/*
// si la petición no trae una sesión válida. /file/* pasa: su manejador exige sesión o token.
func exigirSesion(a *auth.Auth, siguiente http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if p == "/healthz" || p == "/login" || strings.HasPrefix(p, "/assets/") || strings.HasPrefix(p, "/file/") {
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
