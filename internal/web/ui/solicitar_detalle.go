package ui

import (
	"fmt"

	"github.com/PMolina00/maku/internal/meta"
)

// DetalleSolicitar is the model of the /solicitar/{kind}/{tmdbID} page.
// Anio 0 means no year; Poster and Fondo are TMDB paths.
type DetalleSolicitar struct {
	Kind       string
	TMDBID     int64
	Titulo     string
	Sinopsis   string
	Anio       int
	Generos    []string
	Poster     string
	Fondo      string
	Minutos    int
	Temporadas []meta.TemporadaFicha
	Situacion  Situacion
	Lista      []TemporadaDetalle
	Completa   bool // all seasons are covered
}

// TemporadaDetalle is a season of the series form; Marcada is checked by default.
// A non-empty Etiqueta marks a covered season (disabled checkbox).
type TemporadaDetalle struct {
	Numero, Episodios int
	Nombre, Etiqueta  string
	Marcada           bool
}

// NuevoDetalleSolicitar builds the model from the TMDB details.
func NuevoDetalleSolicitar(f meta.Ficha, s Situacion) DetalleSolicitar {
	return DetalleSolicitar{Kind: f.Kind, TMDBID: f.ID, Titulo: f.Titulo, Sinopsis: f.Sinopsis, Anio: f.Anio,
		Generos: f.Generos, Poster: f.Poster, Fondo: f.Fondo, Minutos: f.Minutos, Temporadas: f.Temporadas, Situacion: s}
}

// TextoDuracion returns "Runtime: 2 h 16 min", "Runtime: 45 min" or "" if there are no minutes.
func TextoDuracion(min int) string {
	switch {
	case min <= 0:
		return ""
	case min < 60:
		return fmt.Sprintf("Runtime: %d min", min)
	}
	return fmt.Sprintf("Runtime: %d h %d min", min/60, min%60)
}

// TextoTemporadasFicha counts only the seasons with Numero > 0.
func TextoTemporadasFicha(ts []meta.TemporadaFicha) string {
	n := 0
	for _, t := range ts {
		if t.Numero > 0 {
			n++
		}
	}
	if n == 1 {
		return "1 season"
	}
	return fmt.Sprintf("%d seasons", n)
}
