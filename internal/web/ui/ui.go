// Package ui contiene las plantillas HTML (templ) de maku.
package ui

//go:generate templ generate

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"github.com/PMolina00/maku/internal/store"
	"github.com/a-h/templ"
)

// ArchivoVista es un file con sus pistas.
type ArchivoVista struct {
	Pos     float64 // segundos guardados (0 si no hay)
	Visto   bool
	File    store.File
	Streams []store.Stream
}

// EpisodioVista es un episodio con sus files.
type EpisodioVista struct {
	Numero              int64
	Nombre              string
	Titulo, Descripcion string // de TMDB, vacíos si no hay
	Miniatura           bool   // hay miniatura de TMDB descargada
	Archivos            []ArchivoVista
}

// TemporadaVista es una temporada con sus episodios.
type TemporadaVista struct {
	Numero    int64
	Episodios []EpisodioVista
}

// FichaVista agrupa lo que muestra la ficha de un título.
type FichaVista struct {
	Title      store.Title
	Meta       store.Meta
	Nombre     string // título a mostrar (localizado si existe)
	Principal  PrincipalVista
	Archivos   []ArchivoVista   // películas
	Temporadas []TemporadaVista // series
	EnLista    bool             // el título está en Mi lista
}

// duracion formatea segundos como "1 h 32 min".
func duracion(seg float64) string {
	m := int(seg/60 + 0.5)
	if m >= 60 {
		return fmt.Sprintf("%d h %02d min", m/60, m%60)
	}
	return fmt.Sprintf("%d min", m)
}

func anio(y int) string {
	if y <= 0 {
		return ""
	}
	return fmt.Sprintf("(%d)", y)
}

// pista describe una pista: códec/perfil para vídeo; idioma, título, códec, canales y marcas para el resto.
func pista(s store.Stream) string {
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
		lang = "Sin idioma"
	}
	for _, v := range []string{lang, s.Title, s.Codec} {
		if v != "" {
			p = append(p, v)
		}
	}
	if s.Type == "a" && s.Channels > 0 {
		p = append(p, fmt.Sprintf("%d canales", s.Channels))
	}
	if s.Default {
		p = append(p, "default")
	}
	if s.Forced {
		p = append(p, "forced")
	}
	return strings.Join(p, " · ")
}

// pistasDe filtra las pistas de un tipo (v, a, s).
func pistasDe(ss []store.Stream, tipo string) []store.Stream {
	var out []store.Stream
	for _, s := range ss {
		if s.Type == tipo {
			out = append(out, s)
		}
	}
	return out
}

// resumen devuelve "2 audios · 3 subtítulos".
func resumen(ss []store.Stream) string {
	return plural(len(pistasDe(ss, "a")), "audio", "audios") + " · " + plural(len(pistasDe(ss, "s")), "subtítulo", "subtítulos")
}

func rutaTitulo(id int64) string { return fmt.Sprintf("/title/%d", id) }
func rutaPlay(id int64) string   { return fmt.Sprintf("/play/%d", id) }

func itoa(n int64) string { return fmt.Sprint(n) }

// ReproVista es lo que necesita la página del reproductor.
type ReproVista struct {
	FileID, TitleID int64
	Titulo          string
	Episodio        string  // "T1 · E2" en episodios, vacío en películas
	Pos             float64 // posición a reanudar (0 = desde el inicio)
	Siguiente       string  // ruta del episodio siguiente, vacía si no hay
}

// idSeccion devuelve un id HTML válido (sin espacios) para el encabezado de una sección.
func idSeccion(nombre string) string {
	return "s-" + strings.ReplaceAll(strings.ToLower(nombre), " ", "-")
}

// mmss formatea segundos como "m:ss" o "h:mm:ss".
func mmss(seg float64) string {
	s := int(seg)
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s%3600/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// nombreContinuar da "Título" o "Título · T1 · E2".
func nombreContinuar(c store.Continuar) string {
	if c.Episodio == 0 && c.Temporada == 0 {
		return c.Titulo
	}
	return fmt.Sprintf("%s · T%d · E%d", c.Titulo, c.Temporada, c.Episodio)
}

func ftoa(f float64) string { return fmt.Sprintf("%.0f", f) }

// ContinuarVista es un archivo empezado y si su título tiene imágenes en disco.
type ContinuarVista struct {
	store.Continuar
	Imagen bool
}

// PortadaVista agrupa lo que muestra la portada.
type PortadaVista struct {
	Continuar                                   []ContinuarVista
	Recientes, Series, Peliculas, SinClasificar []store.TituloLista
	Generos                                     []string            // géneros existentes, para los filtros
	Vacia                                       bool                // la biblioteca no tiene títulos
	Destacado                                   *DestacadoVista     // título del héroe (nil si no hay)
	MiLista                                     []store.TituloLista // títulos guardados, el más reciente primero
}

// PrincipalVista es el archivo al que apunta el botón principal de la ficha; Pos > 0 es "Continuar".
type PrincipalVista struct {
	FileID int64
	Pos    float64
}

func rutaPoster(id int64) string { return fmt.Sprintf("/img/%d/poster.jpg", id) }
func rutaFondo(id int64) string  { return fmt.Sprintf("/img/%d/fondo.jpg", id) }

// rutaFiltro devuelve la página de búsqueda con la búsqueda y el género dados.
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

// lineaTitulo da "1988 · 8.1/10" (lo que exista) para el pie de una tarjeta.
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

// nota formatea la nota de TMDB sobre 10.
func nota(n float64) string { return fmt.Sprintf("%.1f/10", n) }

// ListaGeneros separa "Drama, Cine" en sus géneros.
func ListaGeneros(g string) []string {
	var out []string
	for _, x := range strings.Split(g, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// Fila es un par etiqueta/valor de una lista de definición; Clave, si existe, la deja actualizable por admin.js.
type Fila struct{ Etiqueta, Valor, Clave string }

// ErrorVista es el fallo de un archivo durante el escaneo.
type ErrorVista struct{ Archivo, Error string }

// EscaneoVista es la sección de escaneo de la página de administración.
type EscaneoVista struct {
	Fase, FaseTexto, Archivo string
	Lampara, LamparaTexto    string // clase de dp-lamp y texto del estado
	Hechos, Total            int
	Filas                    []Fila
	Errores                  []ErrorVista
	PuedeEscanear            bool
}

// SeccionVista es una sección con filas; Nombre vacío en Filas nil significa "No disponible".
type SeccionVista struct {
	Titulo string
	Filas  []Fila
	Lista  []ItemLista // elementos extra (títulos no encontrados)
	Aviso  string      // texto sobre la lista
}

// MedidorVista es una tarjeta del panel: lectura grande y, si Pct >= 0, un medidor de segmentos.
type MedidorVista struct {
	Clave, Etiqueta, Lectura string
	Pct                      int  // 0 a 100; negativo = sin medidor
	Precaucion               bool // uso por encima de ~80 % del tope
}

// SesionVista es una reproducción HLS activa.
type SesionVista struct{ Archivo, Via, Desde string }

// AdminVista agrupa la página de administración.
type AdminVista struct {
	Escaneo   *EscaneoVista
	Medidores []MedidorVista
	Sesiones  []SesionVista
	Secciones []SeccionVista
	JS        string
}

// segmentosMedidor es la cantidad de segmentos de cada medidor.
const segmentosMedidor = 20

// segmentos devuelve los segmentos del medidor, encendidos los primeros según pct.
func segmentos(pct int) []bool {
	s := make([]bool, segmentosMedidor)
	for i := range s {
		s[i] = i*100 < pct*segmentosMedidor
	}
	return s
}

// temas son los temas de color elegibles (clave, nombre visible).
var temas = [][2]string{{"sec9", "Sección 9"}, {"neotokyo", "Neo-Tokyo"}, {"wired", "Wired"}, {"bebop", "Bebop"}, {"valkyrie", "Valkyrie"}}

// DestacadoVista es el título del héroe: si viene de "Continuar viendo", FileID es el archivo a reanudar.
type DestacadoVista struct {
	store.TituloLista
	Continuar bool
	FileID    int64
}

// arte elige de forma determinista una de las diez carátulas generativas (a1..a10) por ID.
func arte(id int64) string { return fmt.Sprintf("a%d", id%10+1) }

// porcentaje da "37%" para la barra de progreso (acotado a 0..100).
func porcentaje(pos, dur float64) string {
	if dur <= 0 || pos <= 0 {
		return "0%"
	}
	return fmt.Sprintf("%d%%", min(100, int(pos/dur*100)))
}

// lineaHeroe da "2019 · Drama, Cine · 8.1/10" (lo que exista).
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

// muchos indica que una sección tiene tantos títulos que conviene una cuadrícula en vez de una fila.
func muchos(ts []store.TituloLista) bool { return len(ts) > 12 }

var reColor = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// estiloAmb devuelve la variable de luz ambiente ("--amb:#rrggbb") solo si el color es válido.
func estiloAmb(color string) templ.SafeCSS {
	if !reColor.MatchString(color) {
		return ""
	}
	return templ.SafeCSS("--amb:" + color + ";")
}

// BuscarVista es lo que muestra /buscar: los chips de género y los resultados ya ordenados.
type BuscarVista struct {
	Q, Genero string
	Generos   []string // todos los géneros existentes
	Titulos   []store.TituloLista
	Vacia     bool // la biblioteca no tiene títulos
}

// Explorando indica que no hay texto ni género: se muestra todo el catálogo.
func (v BuscarVista) Explorando() bool { return v.Q == "" && v.Genero == "" }

// contadorBuscar da "12 resultados" o, al explorar, "12 títulos".
func (v BuscarVista) contador() string {
	if v.Explorando() {
		return plural(len(v.Titulos), "título", "títulos")
	}
	return plural(len(v.Titulos), "resultado", "resultados")
}

// SugerenciasVista es el panel flotante de la barra: pocos resultados y el total.
type SugerenciasVista struct {
	Q       string
	Titulos []store.TituloLista
	Total   int
}

// tipoTitulo es "Serie" o "Película" para las sugerencias.
func tipoTitulo(t store.TituloLista) string {
	if t.Kind == "show" {
		return "Serie"
	}
	return "Película"
}

// lineaSugerencia da "1988 · Película".
func lineaSugerencia(t store.TituloLista) string {
	if t.Anio > 0 {
		return fmt.Sprintf("%d · %s", t.Anio, tipoTitulo(t))
	}
	return tipoTitulo(t)
}
