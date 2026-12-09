package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// maxResultados is the maximum number of results from BuscarTodo.
const maxResultados = 20

// Resultado is a result of the combined movie and series search on TMDB.
type Resultado struct {
	Kind             string // "movie" or "show"
	ID               int64
	Titulo, Original string
	Anio             int
	Sinopsis, Poster string // Poster is the TMDB relative path, may be empty
}

// BuscarTodo searches TMDB for movies and series at once and returns up to 20 results, excluding people.
func (c *Cliente) BuscarTodo(ctx context.Context, consulta string) ([]Resultado, error) {
	cuerpo, err := c.get(ctx, "/3/search/multi", url.Values{"query": {consulta}, "language": {c.Idioma}})
	if err != nil {
		return nil, err
	}
	return resultadosDe(cuerpo, "combined search")
}

// resultadosDe parses a TMDB response with movies and series mixed:
// it drops people, maps to Resultado and cuts at maxResultados.
func resultadosDe(cuerpo []byte, que string) ([]Resultado, error) {
	var r struct {
		Results []struct {
			resultado
			MediaType  string  `json:"media_type"`
			PosterPath *string `json:"poster_path"`
		} `json:"results"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return nil, fmt.Errorf("parsing %s from TMDB: %w", que, err)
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

// IDsExternos returns the IMDb id and the TVDB id of a movie ("movie") or series ("show").
// A missing or null field gives the zero value.
func (c *Cliente) IDsExternos(ctx context.Context, kind string, id int64) (string, int64, error) {
	var ruta string
	switch kind {
	case "movie":
		ruta = "/3/movie/"
	case "show":
		ruta = "/3/tv/"
	default:
		return "", 0, fmt.Errorf("invalid kind %q: must be \"movie\" or \"show\"", kind)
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
		return "", 0, fmt.Errorf("parsing external ids from TMDB: %w", err)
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
