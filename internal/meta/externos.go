package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// maxResultados es el tope de resultados de BuscarTodo.
const maxResultados = 20

// Resultado es un resultado de la búsqueda conjunta de películas y series en TMDB.
type Resultado struct {
	Kind             string // "movie" o "show"
	ID               int64
	Titulo, Original string
	Anio             int
	Sinopsis, Poster string // Poster es la ruta relativa de TMDB, puede estar vacía
}

// BuscarTodo busca en TMDB películas y series a la vez y devuelve hasta 20 resultados, sin personas.
func (c *Cliente) BuscarTodo(ctx context.Context, consulta string) ([]Resultado, error) {
	cuerpo, err := c.get(ctx, "/3/search/multi", url.Values{"query": {consulta}, "language": {c.Idioma}})
	if err != nil {
		return nil, err
	}
	return resultadosDe(cuerpo, "la búsqueda conjunta")
}

// resultadosDe interpreta una respuesta de TMDB con película y series mezcladas:
// descarta personas, mapea a Resultado y corta en maxResultados.
func resultadosDe(cuerpo []byte, que string) ([]Resultado, error) {
	var r struct {
		Results []struct {
			resultado
			MediaType  string  `json:"media_type"`
			PosterPath *string `json:"poster_path"`
		} `json:"results"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return nil, fmt.Errorf("interpretando %s de TMDB: %w", que, err)
	}
	var out []Resultado
	for _, x := range r.Results {
		if len(out) >= maxResultados {
			break
		}
		res := Resultado{ID: x.ID, Titulo: x.Title, Original: x.OriginalTitle, Sinopsis: x.Overview}
		fecha := x.ReleaseDate
		switch x.MediaType {
		case "movie":
			res.Kind = "movie"
		case "tv":
			res.Kind = "show"
			res.Titulo, res.Original, fecha = x.Name, x.OriginalName, x.FirstAirDate
		default:
			continue
		}
		if len(fecha) >= 4 {
			res.Anio, _ = strconv.Atoi(fecha[:4])
		}
		if x.PosterPath != nil {
			res.Poster = *x.PosterPath
		}
		out = append(out, res)
	}
	return out, nil
}

// IDsExternos devuelve el id de IMDb y el de TVDB de una película ("movie") o serie ("show").
// Un campo ausente o nulo da el valor cero.
func (c *Cliente) IDsExternos(ctx context.Context, kind string, id int64) (string, int64, error) {
	var ruta string
	switch kind {
	case "movie":
		ruta = "/3/movie/"
	case "show":
		ruta = "/3/tv/"
	default:
		return "", 0, fmt.Errorf("tipo %q no válido: debe ser \"movie\" o \"show\"", kind)
	}
	cuerpo, err := c.get(ctx, ruta+strconv.FormatInt(id, 10)+"/external_ids", url.Values{})
	if err != nil {
		return "", 0, err
	}
	var r struct {
		IMDB *string `json:"imdb_id"`
		TVDB *int64  `json:"tvdb_id"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return "", 0, fmt.Errorf("interpretando los ids externos de TMDB: %w", err)
	}
	var imdb string
	var tvdb int64
	if r.IMDB != nil {
		imdb = *r.IMDB
	}
	if r.TVDB != nil {
		tvdb = *r.TVDB
	}
	return imdb, tvdb, nil
}
