// Package ui holds the maku HTML templates (templ).
package ui

//go:generate templ generate

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/PMolina00/maku/internal/store"
	"github.com/a-h/templ"
)

// ArchivoVista is a file with its streams.
type ArchivoVista struct {
	Pos     float64 // saved position in seconds (0 if none)
	Visto   bool
	File    store.File
	Streams []store.Stream
}

// EpisodioVista is an episode with its files.
type EpisodioVista struct {
	Numero              int64
	Nombre              string
	Titulo, Descripcion string // from TMDB, empty if missing
	Miniatura           bool   // a TMDB thumbnail is downloaded
	Archivos            []ArchivoVista
}

// TemporadaVista is a season with its episodes.
type TemporadaVista struct {
	Numero    int64
	Episodios []EpisodioVista
}

// FichaVista holds what a title's details page shows.
type FichaVista struct {
	Title      store.Title
	Meta       store.Meta
	Nombre     string // display title (localized if available)
	Principal  PrincipalVista
	Archivos   []ArchivoVista   // movies
	Temporadas []TemporadaVista // shows
	EnLista    bool             // the title is in My list
}

// duracion formats seconds as "1 h 32 min".
func duracion(seg float64) string {
	m := int(seg/60 + 0.5)
	if m >= 60 {
		return fmt.Sprintf("%d h %02d min", m/60, m%60)
	}
	return fmt.Sprintf("%d min", m)
}

// pista describes a stream: codec/profile for video; language, title, codec, channels and flags for the rest.
func pista(ctx context.Context, s store.Stream) string {
	var p []string
	if s.Type == "v" {
		p = append(p, s.Codec)
		if s.Profile != "" {
			p = append(p, s.Profile)
		}
		return strings.Join(p, " / ")
	}
	lang := s.Lang
	if lang == "und" {
		lang = tr(ctx, "browse.track.no_language")
	}
	for _, v := range []string{lang, s.Title, s.Codec} {
		if v != "" {
			p = append(p, v)
		}
	}
	if s.Type == "a" && s.Channels > 0 {
		p = append(p, trN(ctx, "browse.track.channels", s.Channels))
	}
	if s.Default {
		p = append(p, tr(ctx, "browse.track.default"))
	}
	if s.Forced {
		p = append(p, tr(ctx, "browse.track.forced"))
	}
	return strings.Join(p, " · ")
}

// pistasDe filters the streams of one type (v, a, s).
func pistasDe(ss []store.Stream, tipo string) []store.Stream {
	var out []store.Stream
	for _, s := range ss {
		if s.Type == tipo {
			out = append(out, s)
		}
	}
	return out
}

// resumen returns "2 audio tracks · 3 subtitles".
func resumen(ctx context.Context, ss []store.Stream) string {
	return trN(ctx, "browse.track.audio_tracks", len(pistasDe(ss, "a"))) + " · " + trN(ctx, "browse.track.subtitles", len(pistasDe(ss, "s")))
}

func rutaTitulo(id int64) string { return fmt.Sprintf("/title/%d", id) }
func rutaPlay(id int64) string   { return fmt.Sprintf("/play/%d", id) }

func itoa(n int64) string { return fmt.Sprint(n) }

// ReproVista is what the player page needs.
type ReproVista struct {
	FileID, TitleID int64
	Titulo          string
	Episodio        string  // "S1 · E2" for episodes, empty for movies
	Pos             float64 // position to resume (0 = from the start)
	Siguiente       string  // path of the next episode, empty if none
}

// idSeccion returns a valid HTML id (no spaces) for a section heading.
func idSeccion(nombre string) string {
	return "s-" + strings.ReplaceAll(strings.ToLower(nombre), " ", "-")
}

// mmss formats seconds as "m:ss" or "h:mm:ss".
func mmss(seg float64) string {
	s := int(seg)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// nombreContinuar returns "Title" or "Title · S1 · E2".
func nombreContinuar(ctx context.Context, c store.Continuar) string {
	if c.Episodio == 0 && c.Temporada == 0 {
		return c.Titulo
	}
	return tr(ctx, "browse.home.continue_episode", c.Titulo, c.Temporada, c.Episodio)
}

func ftoa(f float64) string { return fmt.Sprintf("%.0f", f) }

// ContinuarVista is a started file and whether its title has images on disk.
type ContinuarVista struct {
	store.Continuar
	Imagen bool
}

// PortadaVista holds what the home page shows.
type PortadaVista struct {
	Continuar                                   []ContinuarVista
	Recientes, Series, Peliculas, SinClasificar []store.TituloLista
	Generos                                     []string            // existing genres, for the filters
	Vacia                                       bool                // the library has no titles
	Destacado                                   *DestacadoVista     // hero title (nil if none)
	MiLista                                     []store.TituloLista // saved titles, most recent first
}

// PrincipalVista is the file the main details button points to; Pos > 0 means "Resume".
type PrincipalVista struct {
	FileID int64
	Pos    float64
}

func rutaPoster(id int64) string { return fmt.Sprintf("/img/%d/poster.jpg", id) }
func rutaFondo(id int64) string  { return fmt.Sprintf("/img/%d/fondo.jpg", id) }

// rutaFiltro returns the search page for the given query and genre.
func rutaFiltro(q, genero string) string {
	v := url.Values{}
	if q != "" {
		v.Set("q", q)
	}
	if genero != "" {
		v.Set("genero", genero)
	}
	if len(v) == 0 {
		return "/buscar"
	}
	return "/buscar?" + v.Encode()
}

// lineaTitulo returns "1988 · 8.1/10" (whatever exists) for a card caption.
func lineaTitulo(t store.TituloLista) string {
	var p []string
	if t.Anio > 0 {
		p = append(p, fmt.Sprint(t.Anio))
	}
	if t.Nota > 0 {
		p = append(p, nota(t.Nota))
	}
	return strings.Join(p, " · ")
}

// nota formats the TMDB rating out of 10.
func nota(n float64) string { return fmt.Sprintf("%.1f/10", n) }

// ListaGeneros splits "Drama, Film" into its genres.
func ListaGeneros(g string) []string {
	var out []string
	for _, x := range strings.Split(g, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// Fila is a label/value pair of a definition list; Clave, if set, lets admin.js update it.
type Fila struct{ Etiqueta, Valor, Clave string }

// ErrorVista is a file failure during a scan.
type ErrorVista struct{ Archivo, Error string }

// EscaneoVista is the scan section of the admin page.
type EscaneoVista struct {
	Fase, FaseTexto, Archivo string
	Lampara, LamparaTexto    string // dp-lamp class and status text
	Hechos, Total            int
	Filas                    []Fila
	Errores                  []ErrorVista
	PuedeEscanear            bool
}

// SeccionVista is a section with rows; nil Filas means "Not available".
type SeccionVista struct {
	Titulo string
	Filas  []Fila
	Lista  []ItemLista // extra items (titles not found)
	Aviso  string      // text above the list
}

// MedidorVista is a dashboard card: a large readout and, if Pct >= 0, a segmented meter.
type MedidorVista struct {
	Clave, Etiqueta, Lectura string
	Pct                      int  // 0 to 100; negative = no meter
	Precaucion               bool // usage above ~80% of the limit
}

// SesionVista is an active HLS playback.
type SesionVista struct{ Archivo, Via, Desde string }

// AdminVista holds the admin page.
type AdminVista struct {
	Escaneo   *EscaneoVista
	Medidores []MedidorVista
	Sesiones  []SesionVista
	Secciones []SeccionVista
	JS        string
}

// segmentosMedidor is the number of segments of each meter.
const segmentosMedidor = 20

// segmentos returns the meter segments, the first ones lit according to pct.
func segmentos(pct int) []bool {
	s := make([]bool, segmentosMedidor)
	for i := range s {
		s[i] = i*100 < pct*segmentosMedidor
	}
	return s
}

// temas are the selectable color themes (key, display name).
// The display names of the themes are messages browse.theme.<key>; see nombreTema.
var temas = [][2]string{{"sec9", "Section 9"}, {"neotokyo", "Neo-Tokyo"}, {"wired", "Wired"}, {"bebop", "Bebop"}, {"valkyrie", "Valkyrie"}}

// nombreTema is the localized display name of a theme from temas.
func nombreTema(ctx context.Context, t [2]string) string {
	return tr(ctx, "browse.theme."+t[0])
}

// DestacadoVista is the hero title: if it comes from "Continue watching", FileID is the file to resume.
type DestacadoVista struct {
	store.TituloLista
	Continuar bool
	FileID    int64
}

// arte deterministically picks one of the ten generative covers (a1..a10) by ID.
func arte(id int64) string { return fmt.Sprintf("a%d", id%10+1) }

// porcentaje returns "37%" for the progress bar (clamped to 0..100).
func porcentaje(pos, dur float64) string {
	if dur <= 0 || pos <= 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", min(100, int(pos/dur*100)))
}

// lineaHeroe returns "2019 · Drama, Film · 8.1/10" (whatever exists).
func lineaHeroe(t store.TituloLista) string {
	var p []string
	if t.Anio > 0 {
		p = append(p, fmt.Sprint(t.Anio))
	}
	if g := strings.Join(ListaGeneros(t.Generos), ", "); g != "" {
		p = append(p, g)
	}
	if t.Nota > 0 {
		p = append(p, nota(t.Nota))
	}
	return strings.Join(p, " · ")
}

// muchos reports whether a section has so many titles that a grid suits it better than a row.
func muchos(ts []store.TituloLista) bool { return len(ts) > 12 }

var reColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// estiloAmb returns the ambient light variable ("--amb:#rrggbb") only if the color is valid.
func estiloAmb(color string) templ.SafeCSS {
	if !reColor.MatchString(color) {
		return ""
	}
	return templ.SafeCSS("--amb:" + color + ";")
}

// BuscarVista is what /buscar shows: genre chips and the sorted results.
type BuscarVista struct {
	Q, Genero string
	Generos   []string // all existing genres
	Titulos   []store.TituloLista
	Vacia     bool // the library has no titles
}

// Explorando reports that there is no query or genre: the whole catalog is shown.
func (v BuscarVista) Explorando() bool { return v.Q == "" && v.Genero == "" }

// contador returns "12 results" or, when browsing, "12 titles".
func (v BuscarVista) contador(ctx context.Context) string {
	if v.Explorando() {
		return trN(ctx, "browse.search.titles", len(v.Titulos))
	}
	return trN(ctx, "browse.search.results", len(v.Titulos))
}

// SugerenciasVista is the search bar dropdown: a few results and the total.
type SugerenciasVista struct {
	Q       string
	Titulos []store.TituloLista
	Total   int
}

// tipoTitulo is "Series" or "Movie" for the suggestions.
func tipoTitulo(ctx context.Context, t store.TituloLista) string {
	if t.Kind == "show" {
		return tr(ctx, "browse.kind.series")
	}
	return tr(ctx, "browse.kind.movie")
}

// lineaSugerencia returns "1988 · Movie".
func lineaSugerencia(ctx context.Context, t store.TituloLista) string {
	if t.Anio > 0 {
		return fmt.Sprintf("%d · %s", t.Anio, tipoTitulo(ctx, t))
	}
	return tipoTitulo(ctx, t)
}
