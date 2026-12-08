// Package meta obtiene metadatos y pósters de TMDB para los títulos de la biblioteca.
package meta

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/PMolina00/maku/internal/store"
)

// ErrNoEncontrado indica que TMDB no tiene ningún resultado para el título.
var ErrNoEncontrado = errors.New("título no encontrado en TMDB")

const (
	baseTMDB     = "https://api.themoviedb.org"
	baseImagenes = "https://image.tmdb.org/t/p"
	maxEspera    = 10 * time.Second
)

// Cliente es un cliente mínimo de la API v3 de TMDB.
type Cliente struct {
	Base, BaseImg string // configurables para los tests
	Clave, Idioma string
	HTTP          *http.Client
	Intervalo     time.Duration // mínimo entre peticiones (~4 por segundo)

	mu      sync.Mutex
	proxima time.Time
}

// Nuevo crea un cliente contra el TMDB real.
func Nuevo(clave, idioma string) *Cliente {
	return &Cliente{Base: baseTMDB, BaseImg: baseImagenes, Clave: clave, Idioma: idioma,
		HTTP: &http.Client{Timeout: 15 * time.Second}, Intervalo: 250 * time.Millisecond}
}

// esperar duerme d respetando ctx.
func esperar(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// turno reserva el siguiente hueco para respetar el ritmo máximo de peticiones.
func (c *Cliente) turno(ctx context.Context) error {
	c.mu.Lock()
	ahora := time.Now()
	espera := max(c.proxima.Sub(ahora), 0)
	c.proxima = ahora.Add(espera + c.Intervalo)
	c.mu.Unlock()
	return esperar(ctx, espera)
}

// sinURL quita la URL (que lleva la clave) de los errores de net/http.
func sinURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// get hace GET ruta?params y devuelve el cuerpo; reintenta una vez ante 429. La clave nunca aparece en los errores.
func (c *Cliente) get(ctx context.Context, ruta string, params url.Values) ([]byte, error) {
	params.Set("api_key", c.Clave)
	for intento := 0; ; intento++ {
		if err := c.turno(ctx); err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+ruta+"?"+params.Encode(), nil)
		if err != nil {
			return nil, fmt.Errorf("petición a TMDB %s: %w", ruta, sinURL(err))
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, fmt.Errorf("petición a TMDB %s: %w", ruta, sinURL(err))
		}
		cuerpo, errLeer := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests && intento == 0 {
			seg, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
			if err := esperar(ctx, min(time.Duration(seg)*time.Second, maxEspera)); err != nil {
				return nil, err
			}
			continue
		}
		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode == http.StatusNotFound {
				return nil, fmt.Errorf("TMDB %s respondió 404: %w", ruta, ErrNoEncontrado)
			}
			return nil, fmt.Errorf("TMDB %s respondió %d", ruta, resp.StatusCode)
		}
		if errLeer != nil {
			return nil, fmt.Errorf("leyendo la respuesta de TMDB %s: %w", ruta, sinURL(errLeer))
		}
		return cuerpo, nil
	}
}

// normalizar deja solo letras y dígitos en minúscula para comparar títulos.
func normalizar(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

type resultado struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Name          string `json:"name"`
	OriginalTitle string `json:"original_title"`
	OriginalName  string `json:"original_name"`
	Overview      string `json:"overview"`
	ReleaseDate   string `json:"release_date"`
	FirstAirDate  string `json:"first_air_date"`
}

// buscar hace una petición de búsqueda (con el año a, o sin él si a es 0) y devuelve los resultados de TMDB.
func (c *Cliente) buscar(ctx context.Context, kind, nombre string, a int) ([]resultado, error) {
	ruta, claveAnio := "/3/search/movie", "year"
	if kind == "show" {
		ruta, claveAnio = "/3/search/tv", "first_air_date_year"
	}
	p := url.Values{"query": {nombre}, "language": {c.Idioma}}
	if a > 0 {
		p.Set(claveAnio, strconv.Itoa(a))
	}
	cuerpo, err := c.get(ctx, ruta, p)
	if err != nil {
		return nil, err
	}
	var r struct {
		Results []resultado `json:"results"`
	}
	if err := json.Unmarshal(cuerpo, &r); err != nil {
		return nil, fmt.Errorf("interpretando la búsqueda de TMDB: %w", err)
	}
	return r.Results, nil
}

// Buscar devuelve el id de TMDB de la película (kind "movie") o serie ("show"); prueba con año y luego sin él.
func (c *Cliente) Buscar(ctx context.Context, kind, nombre string, anio int) (int64, error) {
	anios := []int{0}
	if anio > 0 {
		anios = []int{anio, 0}
	}
	for _, a := range anios {
		rs, err := c.buscar(ctx, kind, nombre, a)
		if err != nil {
			return 0, err
		}
		if len(rs) == 0 {
			continue
		}
		quiero := normalizar(nombre)
		for _, x := range rs {
			for _, t := range []string{x.Title, x.Name, x.OriginalTitle, x.OriginalName} {
				if t != "" && normalizar(t) == quiero {
					return x.ID, nil
				}
			}
		}
		return rs[0].ID, nil
	}
	return 0, ErrNoEncontrado
}

type detalle struct {
	Title         string `json:"title"`
	Name          string `json:"name"`
	OriginalTitle string `json:"original_title"`
	OriginalName  string `json:"original_name"`
	Overview      string `json:"overview"`
	Genres        []struct {
		Name string `json:"name"`
	} `json:"genres"`
	VoteAverage    float64 `json:"vote_average"`
	ReleaseDate    string  `json:"release_date"`
	FirstAirDate   string  `json:"first_air_date"`
	Runtime        int     `json:"runtime"`
	EpisodeRunTime []int   `json:"episode_run_time"`
	PosterPath     string  `json:"poster_path"`
	BackdropPath   string  `json:"backdrop_path"`
}

func (c *Cliente) detalle(ctx context.Context, ruta, idioma string) (detalle, error) {
	var d detalle
	cuerpo, err := c.get(ctx, ruta, url.Values{"language": {idioma}})
	if err != nil {
		return d, err
	}
	if err := json.Unmarshal(cuerpo, &d); err != nil {
		return d, fmt.Errorf("interpretando el detalle de TMDB: %w", err)
	}
	return d, nil
}

// Detalle obtiene los metadatos del id de TMDB; si la descripción viene vacía la pide en en-US.
func (c *Cliente) Detalle(ctx context.Context, kind string, id int64) (store.Meta, error) {
	ruta := "/3/movie/" + strconv.FormatInt(id, 10)
	if kind == "show" {
		ruta = "/3/tv/" + strconv.FormatInt(id, 10)
	}
	d, err := c.detalle(ctx, ruta, c.Idioma)
	if err != nil {
		return store.Meta{}, err
	}
	if d.Overview == "" && c.Idioma != "en-US" {
		if en, err := c.detalle(ctx, ruta, "en-US"); err == nil {
			d.Overview = en.Overview
		}
	}
	m := store.Meta{TmdbID: id, Titulo: d.Title, Original: d.OriginalTitle, Descripcion: d.Overview, Nota: d.VoteAverage,
		Minutos: d.Runtime, PosterPath: d.PosterPath, FondoPath: d.BackdropPath}
	fecha := d.ReleaseDate
	if kind == "show" {
		m.Titulo, m.Original, fecha = d.Name, d.OriginalName, d.FirstAirDate
		if len(d.EpisodeRunTime) > 0 {
			m.Minutos = d.EpisodeRunTime[0]
		}
	}
	if len(fecha) >= 4 {
		m.Anio, _ = strconv.Atoi(fecha[:4])
	}
	var gs []string
	for _, g := range d.Genres {
		gs = append(gs, g.Name)
	}
	m.Generos = strings.Join(gs, ", ")
	return m, nil
}
