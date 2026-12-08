package meta

import (
	"context"
	"fmt"
	"strconv"
)

// maxCandidatos es el tope de resultados que ofrece la búsqueda manual.
const maxCandidatos = 10

// Candidato es un resultado de la búsqueda en TMDB para elegir a mano.
type Candidato struct {
	ID               int64
	Titulo, Original string
	Anio             int
	Sinopsis         string
}

// Candidatos devuelve hasta 10 resultados de TMDB del tipo kind ("movie" o "show"); prueba con año y luego sin él.
func (c *Cliente) Candidatos(ctx context.Context, kind, nombre string, anio int) ([]Candidato, error) {
	anios := []int{0}
	if anio > 0 {
		anios = []int{anio, 0}
	}
	for _, a := range anios {
		rs, err := c.buscar(ctx, kind, nombre, a)
		if err != nil {
			return nil, err
		}
		var out []Candidato
		for _, x := range rs {
			if len(out) >= maxCandidatos {
				break
			}
			cand := Candidato{ID: x.ID, Titulo: x.Title, Original: x.OriginalTitle, Sinopsis: x.Overview}
			fecha := x.ReleaseDate
			if kind == "show" {
				cand.Titulo, cand.Original, fecha = x.Name, x.OriginalName, x.FirstAirDate
			}
			if len(fecha) >= 4 {
				cand.Anio, _ = strconv.Atoi(fecha[:4])
			}
			if cand.Original == cand.Titulo {
				cand.Original = ""
			}
			out = append(out, cand)
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return nil, fmt.Errorf("sin resultados: %w", ErrNoEncontrado)
}
