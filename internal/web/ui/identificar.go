package ui

import (
	"fmt"
	"strconv"

	"github.com/PMolina00/maku/internal/store"
)

// ItemLista is an item of a dashboard section list; with Href it is a link.
type ItemLista struct{ Texto, Href string }

// CandidatoVista is a TMDB search result.
type CandidatoVista struct {
	ID                         int64
	Titulo, Original, Sinopsis string
	Anio                       int
}

// IdentificarVista is the page to fix a title's identification.
type IdentificarVista struct {
	Title      store.Title
	Nombre     string // displayed title (the identified one if any)
	TMDBActivo bool
	Q, Anio    string // search form values
	Buscado    bool
	Candidatos []CandidatoVista
	Aviso      string // search message (no results, TMDB error)
}

func rutaIdentificar(id int64) string { return fmt.Sprintf("/title/%d/identificar", id) }

func anioCand(a int) string {
	if a <= 0 {
		return ""
	}
	return strconv.Itoa(a)
}

func idTexto(id int64) string { return itoa(id) }
