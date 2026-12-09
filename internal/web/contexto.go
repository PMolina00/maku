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

// porTokenEscaneo reports whether the request came in without a session using the scan token (conTokenEscaneo).
func porTokenEscaneo(r *http.Request) bool {
	v, _ := r.Context().Value(ctxTokenEscaneo).(bool)
	return v
}

// conCuenta returns a derived request carrying the account and the active profile
// (0 if none) in its context.
func conCuenta(r *http.Request, c store.Cuenta, perfil int64) *http.Request {
	ctx := context.WithValue(r.Context(), ctxCuenta, c)
	ctx = context.WithValue(ctx, ctxPerfil, perfil)
	return r.WithContext(ctx)
}

// cuentaDe returns the request's account; ok=false if there is no session.
func cuentaDe(r *http.Request) (store.Cuenta, bool) {
	c, ok := r.Context().Value(ctxCuenta).(store.Cuenta)
	return c, ok
}

// perfilDe returns the active profile; ok=false if there is none (0).
func perfilDe(r *http.Request) (int64, bool) {
	p, _ := r.Context().Value(ctxPerfil).(int64)
	return p, p != 0
}
