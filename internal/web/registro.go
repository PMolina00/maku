package web

import "net/http"

// rutasRegistradas son las funciones que NuevoRouter llama tras los registrarX, en orden de registro.
var rutasRegistradas []func(*http.ServeMux, Deps)

// registrarRutas añade f a las funciones que NuevoRouter invoca con su mux y sus Deps.
func registrarRutas(f func(*http.ServeMux, Deps)) {
	rutasRegistradas = append(rutasRegistradas, f)
}
