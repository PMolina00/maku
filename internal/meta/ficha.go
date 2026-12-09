package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
)

// TemporadaFicha is a season of a series in the record.
type TemporadaFicha struct {
	Numero    int
	Nombre    string
	Episodios int
	Anio      int
}

// Ficha gathers what the title detail page shows.
type Ficha struct {
	Kind, Original, Titulo string
	ID                     int64
	Anio                   int
	Sinopsis               string
	Generos                []string
	Minutos                int
	Poster, Fondo          string
	Temporadas             []TemporadaFicha
}

// detalleFicha is the TMDB detail plus the seasons of a series.
type detalleFicha struct {
	detalle
	Seasons []struct {
		Numero    int    `json:"season_number"`
		Nombre    string `json:"name"`
		Episodios int    `json:"episode_count"`
		AirDate   string `json:"air_date"`
	} `json:"seasons"`
}

func (c *Cliente) detalleFicha(ctx context.Context, ruta, idioma string) (detalleFicha, error) {
	var d detalleFicha
	cuerpo, err := c.get(ctx, ruta, url.Values{"language": {idioma}})
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(cuerpo, &d); err != nil {
		return d, fmt.Errorf("parsing record from TMDB: %w", err)
	}
	return d, nil
}

func anioDe(fecha string) int {
	if len(fecha) < 4 {
		return 0
	}
	a, _ := strconv.Atoi(fecha[:4])
	return a
}

// Ficha gets the record for the TMDB id; kind "movie" or "show" makes a single request (plus one in en-US if the synopsis is empty).
func (c *Cliente) Ficha(ctx context.Context, kind string, id int64) (Ficha, error) {
	if kind != "movie" && kind != "show" {
		return Ficha{}, fmt.Errorf("invalid kind %q for the record", kind)
	}
	ruta := "/3/movie/" + strconv.FormatInt(id, 10)
	if kind == "show" {
		ruta = "/3/tv/" + strconv.FormatInt(id, 10)
	}
	d, err := c.detalleFicha(ctx, ruta, c.Idioma)
	if err != nil {
		return Ficha{}, err
	}
	if d.Overview == "" && c.Idioma != "en-US" {
		if en, err := c.detalleFicha(ctx, ruta, "en-US"); err == nil {
			d.Overview = en.Overview
		}
	}
	f := Ficha{Kind: kind, ID: id, Titulo: d.Title, Original: d.OriginalTitle, Sinopsis: d.Overview,
		Minutos: d.Runtime, Poster: d.PosterPath, Fondo: d.BackdropPath, Anio: anioDe(d.ReleaseDate)}
	if kind == "show" {
		f.Titulo, f.Original, f.Anio = d.Name, d.OriginalName, anioDe(d.FirstAirDate)
		f.Minutos = 0
		if len(d.EpisodeRunTime) > 0 {
			f.Minutos = d.EpisodeRunTime[0]
		}
		for _, s := range d.Seasons {
			f.Temporadas = append(f.Temporadas, TemporadaFicha{Numero: s.Numero, Nombre: s.Nombre, Episodios: s.Episodios, Anio: anioDe(s.AirDate)})
		}
		sort.Slice(f.Temporadas, func(i, j int) bool { return f.Temporadas[i].Numero < f.Temporadas[j].Numero })
	}
	for _, g := range d.Genres {
		f.Generos = append(f.Generos, g.Name)
	}
	return f, nil
}
