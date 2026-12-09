package meta

import (
	"context"
	"fmt"
	"strconv"
)

// maxCandidatos is the maximum number of results offered by the manual search.
const maxCandidatos = 10

// Candidato is a TMDB search result to pick by hand.
type Candidato struct {
	ID               int64
	Titulo, Original string
	Anio             int
	Sinopsis         string
}

// Candidatos returns up to 10 TMDB results of type kind ("movie" or "show"); it tries with the year and then without it.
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
	return nil, fmt.Errorf("no results: %w", ErrNoEncontrado)
}
