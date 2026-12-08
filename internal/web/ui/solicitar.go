package ui

import "fmt"

// Situacion es lo que se puede hacer con un resultado de la búsqueda en TMDB.
type Situacion int

const (
	Solicitar Situacion = iota
	YaEsta
	YaSolicitada
	NoDisponible
)

// sinopsisMax es el máximo de caracteres (runas) de la sinopsis en la lista.
const sinopsisMax = 200

// ResultadoSolicitar es un resultado de TMDB con su situación.
// Kind es "movie" o "show"; Anio 0 significa sin año.
// Ficha se usa con YaEsta y Estado con YaSolicitada.
type ResultadoSolicitar struct {
	TMDBID    int64
	Kind      string
	Titulo    string
	Anio      int
	Sinopsis  string
	Poster    string // ruta de TMDB; vacía sin póster
	Situacion Situacion
	Ficha     string
	Estado    string
}

// SolicitarVista es el modelo de la página /solicitar.
// Mensaje, si no está vacío, es el aviso de un intento de solicitud que no se pudo registrar.
type SolicitarVista struct {
	Q          string
	Resultados []ResultadoSolicitar
	Filas      []FilaSolicitar
	Mensaje    string
}

// FilaSolicitar es una fila de destacados; si no tiene resultados no se pinta.
type FilaSolicitar struct {
	Titulo     string
	Resultados []ResultadoSolicitar
}

func (r ResultadoSolicitar) tipo() string {
	if r.Kind == "movie" {
		return "Película"
	}
	return "Serie"
}

func (r ResultadoSolicitar) linea() string {
	if r.Anio == 0 {
		return r.tipo()
	}
	return fmt.Sprintf("%d · %s", r.Anio, r.tipo())
}

func (r ResultadoSolicitar) resumen() string {
	s := []rune(r.Sinopsis)
	if len(s) <= sinopsisMax {
		return r.Sinopsis
	}
	return string(s[:sinopsisMax]) + "…"
}
