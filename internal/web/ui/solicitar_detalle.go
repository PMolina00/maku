package ui

import (
	"fmt"

	"github.com/PMolina00/maku/internal/meta"
)

// DetalleSolicitar es el modelo de la página /solicitar/{kind}/{tmdbID}.
// Anio 0 significa sin año; Poster y Fondo son rutas de TMDB.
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
	Completa   bool // todas las temporadas están cubiertas
}

// TemporadaDetalle es una temporada del formulario de series; Marcada va marcada por defecto.
// Etiqueta no vacía indica temporada cubierta (casilla deshabilitada).
type TemporadaDetalle struct {
	Numero, Episodios int
	Nombre, Etiqueta  string
	Marcada           bool
}

// NuevoDetalleSolicitar construye el modelo desde la ficha de TMDB.
func NuevoDetalleSolicitar(f meta.Ficha, s Situacion) DetalleSolicitar {
	return DetalleSolicitar{Kind: f.Kind, TMDBID: f.ID, Titulo: f.Titulo, Sinopsis: f.Sinopsis, Anio: f.Anio,
		Generos: f.Generos, Poster: f.Poster, Fondo: f.Fondo, Minutos: f.Minutos, Temporadas: f.Temporadas, Situacion: s}
}

// TextoDuracion da "Duración: 2 h 16 min", "Duración: 45 min" o "" si no hay minutos.
func TextoDuracion(min int) string {
	switch {
	case min <= 0:
		return ""
	case min < 60:
		return fmt.Sprintf("Duración: %d min", min)
	}
	return fmt.Sprintf("Duración: %d h %d min", min/60, min%60)
}

// TextoTemporadasFicha cuenta solo las temporadas con Numero > 0.
func TextoTemporadasFicha(ts []meta.TemporadaFicha) string {
	n := 0
	for _, t := range ts {
		if t.Numero > 0 {
			n++
		}
	}
	if n == 1 {
		return "1 temporada"
	}
	return fmt.Sprintf("%d temporadas", n)
}
