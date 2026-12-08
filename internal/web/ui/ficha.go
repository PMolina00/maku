package ui

import (
	"fmt"
	"strings"

	"github.com/PMolina00/maku/internal/store"
)

// tituloError da el título de la página de error según el código HTTP.
func tituloError(codigo int) string {
	if codigo == 404 {
		return "No encontramos esa página"
	}
	return "Algo salió mal"
}

// archivosDe lista todos los archivos de la ficha (películas y episodios).
func archivosDe(f FichaVista) []ArchivoVista {
	out := append([]ArchivoVista(nil), f.Archivos...)
	for _, t := range f.Temporadas {
		for _, e := range t.Episodios {
			out = append(out, e.Archivos...)
		}
	}
	return out
}

// episodioDe busca la temporada y el episodio de un archivo (ok=false si no es de una serie).
func episodioDe(f FichaVista, fileID int64) (temp, ep int64, ok bool) {
	for _, t := range f.Temporadas {
		for _, e := range t.Episodios {
			for _, a := range e.Archivos {
				if a.File.ID == fileID {
					return t.Numero, e.Numero, true
				}
			}
		}
	}
	return 0, 0, false
}

// etiquetaPrincipal es el texto del botón principal: "Reproducir", "Continuar (2:05)" o "Continuar T1:E6".
func etiquetaPrincipal(f FichaVista) string {
	if f.Principal.Pos <= 0 {
		return "Reproducir"
	}
	if t, e, ok := episodioDe(f, f.Principal.FileID); ok {
		return fmt.Sprintf("Continuar T%d:E%d", t, e)
	}
	return "Continuar (" + mmss(f.Principal.Pos) + ")"
}

// lineaFicha da "2019 · 8.1/10 · 2 temporadas · 24 episodios" o, en películas, con la duración.
func lineaFicha(f FichaVista) string {
	var p []string
	if f.Title.Year > 0 {
		p = append(p, fmt.Sprint(f.Title.Year))
	}
	if f.Meta.Nota > 0 {
		p = append(p, nota(f.Meta.Nota))
	}
	if len(f.Temporadas) > 0 {
		n := 0
		for _, t := range f.Temporadas {
			n += len(t.Episodios)
		}
		p = append(p, plural(len(f.Temporadas), "temporada", "temporadas"), plural(n, "episodio", "episodios"))
	} else if f.Meta.Minutos > 0 {
		p = append(p, duracion(float64(f.Meta.Minutos)*60))
	} else if len(f.Archivos) > 0 {
		p = append(p, duracion(f.Archivos[0].File.Duration))
	}
	return strings.Join(p, " · ")
}

// quedan da "En curso · quedan 12 min" para un archivo empezado.
func quedan(a ArchivoVista) string {
	return fmt.Sprintf("En curso · quedan %d min", max(1, int((a.File.Duration-a.Pos)/60+0.5)))
}

// enCurso indica que el archivo está empezado y no visto.
func enCurso(a ArchivoVista) bool { return !a.Visto && a.Pos > 10 }

// vistoPos es la posición para la barra: la duración completa si está visto.
func vistoPos(a ArchivoVista) float64 {
	if a.Visto {
		return a.File.Duration
	}
	return a.Pos
}

// vistosDe cuenta los episodios vistos de una temporada.
func vistosDe(t TemporadaVista) int {
	n := 0
	for _, e := range t.Episodios {
		if len(e.Archivos) > 0 && e.Archivos[0].Visto {
			n++
		}
	}
	return n
}

// tecnico es el archivo cuya ficha técnica se muestra: el del botón principal o el primero.
func tecnico(f FichaVista) (ArchivoVista, bool) {
	todos := archivosDe(f)
	for _, a := range todos {
		if a.File.ID == f.Principal.FileID {
			return a, true
		}
	}
	if len(todos) > 0 {
		return todos[0], true
	}
	return ArchivoVista{}, false
}

// pistaVideo da "h264 / High · 1080p".
func pistaVideo(s store.Stream) string {
	t := pista(s)
	if s.Height > 0 {
		t += fmt.Sprintf(" · %dp", s.Height)
	}
	return t
}

// tamano formatea bytes como "1.4 GB" o "820 MB".
func tamano(b int64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%d MB", b>>20)
}

// arteEp elige una carátula determinista para un episodio sin miniatura.
func arteEp(f FichaVista, t, e int64) string { return arte(f.Title.ID + t*7 + e) }

// plural elige la forma singular o plural según n ("1 audio", "2 audios").
func plural(n int, uno, varios string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, uno)
	}
	return fmt.Sprintf("%d %s", n, varios)
}

// contenedor da un nombre corto legible para el formato de ffmpeg ("mov,mp4,m4a,3gp,3g2,mj2" -> "MP4").
func contenedor(fmtFF string) string {
	partes := strings.Split(strings.ToLower(fmtFF), ",")
	tiene := func(x string) bool {
		for _, p := range partes {
			if strings.TrimSpace(p) == x {
				return true
			}
		}
		return false
	}
	for _, c := range []struct{ clave, nombre string }{
		{"matroska", "MKV"}, {"mp4", "MP4"}, {"mov", "MOV"}, {"avi", "AVI"}, {"webm", "WebM"}, {"mpegts", "TS"},
		{"flv", "FLV"}, {"asf", "WMV"}, {"ogg", "OGG"}, {"mpeg", "MPEG"},
	} {
		if tiene(c.clave) {
			return c.nombre
		}
	}
	return strings.ToUpper(strings.TrimSpace(partes[0]))
}

// rutaMiniatura es la miniatura de un episodio guardada por M-37.
func rutaMiniatura(titleID, temp, ep int64) string {
	return fmt.Sprintf("/img/%d/ep/%dx%d.jpg", titleID, temp, ep)
}

// nombreEpisodio prefiere el título de TMDB al del nombre de archivo.
func nombreEpisodio(e EpisodioVista) string {
	if e.Titulo != "" {
		return e.Titulo
	}
	return e.Nombre
}

// aprietan da el valor de aria-pressed.
func aprietan(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
