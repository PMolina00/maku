package web

import (
	"context"
	"net/http"

	"github.com/PMolina00/maku/internal/store"
)

type claveCtx int

const (
	ctxCuenta claveCtx = iota
	ctxPerfil
	ctxTokenEscaneo
)

// porTokenEscaneo indica si la petición entró sin sesión con el token de escaneo (conTokenEscaneo).
func porTokenEscaneo(r *http.Request) bool {
	v, _ := r.Context().Value(ctxTokenEscaneo).(bool)
	return v
}

// conCuenta devuelve una petición derivada con la cuenta y el perfil activo
// (0 si no hay) en su contexto.
func conCuenta(r *http.Request, c store.Cuenta, perfil int64) *http.Request {
	ctx := context.WithValue(r.Context(), ctxCuenta, c)
	ctx = context.WithValue(ctx, ctxPerfil, perfil)
	return r.WithContext(ctx)
}

// cuentaDe devuelve la cuenta de la petición; ok=false si no hay sesión.
func cuentaDe(r *http.Request) (store.Cuenta, bool) {
	c, ok := r.Context().Value(ctxCuenta).(store.Cuenta)
	return c, ok
}

// perfilDe devuelve el perfil activo; ok=false si no hay (0).
func perfilDe(r *http.Request) (int64, bool) {
	p, _ := r.Context().Value(ctxPerfil).(int64)
	return p, p != 0
}
