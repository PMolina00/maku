package web

import "net/http"

// rutasRegistradas are the functions NuevoRouter calls after the registrarX ones, in registration order.
var rutasRegistradas []func(*http.ServeMux, Deps)

// registrarRutas adds f to the functions NuevoRouter invokes with its mux and Deps.
func registrarRutas(f func(*http.ServeMux, Deps)) {
	rutasRegistradas = append(rutasRegistradas, f)
}
