package ui

import (
	"context"
	"fmt"
)

// Situacion is what can be done with a TMDB search result.
type Situacion int

const (
	Solicitar Situacion = iota
	YaEsta
	YaSolicitada
	NoDisponible
)

// sinopsisMax is the maximum synopsis length (in runes) in the list.
const sinopsisMax = 200

// ResultadoSolicitar is a TMDB result with its situation.
// Kind is "movie" or "show"; Anio 0 means no year.
// Ficha is used with YaEsta and Estado with YaSolicitada.
type ResultadoSolicitar struct {
	TMDBID    int64
	Kind      string
	Titulo    string
	Anio      int
	Sinopsis  string
	Poster    string // TMDB path; empty without a poster
	Situacion Situacion
	Ficha     string
	Estado    string
}

// SolicitarVista is the model of the /solicitar page.
// Mensaje, if not empty, reports a request attempt that could not be recorded.
type SolicitarVista struct {
	Q          string
	Resultados []ResultadoSolicitar
	Filas      []FilaSolicitar
	Mensaje    string
}

// FilaSolicitar is a featured row; it is not rendered without results.
type FilaSolicitar struct {
	Titulo     string
	Resultados []ResultadoSolicitar
}

func (r ResultadoSolicitar) tipo(ctx context.Context) string {
	if r.Kind == "movie" {
		return tr(ctx, "requests.kind.movie")
	}
	return tr(ctx, "requests.kind.show")
}

func (r ResultadoSolicitar) linea(ctx context.Context) string {
	if r.Anio == 0 {
		return r.tipo(ctx)
	}
	return fmt.Sprintf("%d · %s", r.Anio, r.tipo(ctx))
}

func (r ResultadoSolicitar) resumen() string {
	s := []rune(r.Sinopsis)
	if len(s) <= sinopsisMax {
		return r.Sinopsis
	}
	return string(s[:sinopsisMax]) + "…"
}
