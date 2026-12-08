package ui

import (
	"fmt"
	"strconv"

	"github.com/PMolina00/maku/internal/store"
)

// ItemLista es un elemento de la lista de una sección del panel; con Href es un enlace.
type ItemLista struct{ Texto, Href string }

// CandidatoVista es un resultado de la búsqueda en TMDB.
type CandidatoVista struct {
	ID                         int64
	Titulo, Original, Sinopsis string
	Anio                       int
}

// IdentificarVista es la página para corregir la identificación de un título.
type IdentificarVista struct {
	Title      store.Title
	Nombre     string // título que se muestra (el identificado si lo hay)
	TMDBActivo bool
	Q, Anio    string // valores del formulario de búsqueda
	Buscado    bool
	Candidatos []CandidatoVista
	Aviso      string // mensaje de la búsqueda (sin resultados, error de TMDB)
}

func rutaIdentificar(id int64) string { return fmt.Sprintf("/title/%d/identificar", id) }

func anioCand(a int) string {
	if a <= 0 {
		return ""
	}
	return strconv.Itoa(a)
}

func idTexto(id int64) string { return itoa(id) }
