package ui

import (
	"fmt"
	"strings"

	"github.com/PMolina00/maku/internal/store"
)

// tituloError returns the error page title for the HTTP status code.
func tituloError(codigo int) string {
	if codigo == 404 {
		return "We couldn't find that page"
	}
	return "Something went wrong"
}

// archivosDe lists all files of the details page (movies and episodes).
func archivosDe(f FichaVista) []ArchivoVista {
	out := append([]ArchivoVista(nil), f.Archivos...)
	for _, t := range f.Temporadas {
		for _, e := range t.Episodios {
			out = append(out, e.Archivos...)
		}
	}
	return out
}

// episodioDe finds the season and episode of a file (ok=false if it is not part of a series).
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

// etiquetaPrincipal is the main button text: "Play", "Resume (2:05)" or "Resume S1:E6".
func etiquetaPrincipal(f FichaVista) string {
	if f.Principal.Pos <= 0 {
		return "Play"
	}
	if t, e, ok := episodioDe(f, f.Principal.FileID); ok {
		return fmt.Sprintf("Resume S%d:E%d", t, e)
	}
	return "Resume (" + mmss(f.Principal.Pos) + ")"
}

// lineaFicha returns "2019 · 8.1/10 · 2 seasons · 24 episodes" or, for movies, the runtime.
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
		p = append(p, plural(len(f.Temporadas), "season", "seasons"), plural(n, "episode", "episodes"))
	} else if f.Meta.Minutos > 0 {
		p = append(p, duracion(float64(f.Meta.Minutos)*60))
	} else if len(f.Archivos) > 0 {
		p = append(p, duracion(f.Archivos[0].File.Duration))
	}
	return strings.Join(p, " · ")
}

// quedan returns "In progress · 12 min left" for a started file.
func quedan(a ArchivoVista) string {
	return fmt.Sprintf("In progress · %d min left", max(1, int((a.File.Duration-a.Pos)/60+0.5)))
}

// enCurso reports whether the file is started and not watched.
func enCurso(a ArchivoVista) bool { return !a.Visto && a.Pos > 10 }

// vistoPos is the position for the progress bar: the full duration if watched.
func vistoPos(a ArchivoVista) float64 {
	if a.Visto {
		return a.File.Duration
	}
	return a.Pos
}

// vistosDe counts the watched episodes of a season.
func vistosDe(t TemporadaVista) int {
	n := 0
	for _, e := range t.Episodios {
		if len(e.Archivos) > 0 && e.Archivos[0].Visto {
			n++
		}
	}
	return n
}

// tecnico is the file whose technical details are shown: the main button's file or the first one.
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

// pistaVideo returns "h264 / High · 1080p".
func pistaVideo(s store.Stream) string {
	t := pista(s)
	if s.Height > 0 {
		t += fmt.Sprintf(" · %dp", s.Height)
	}
	return t
}

// tamano formats bytes as "1.4 GB" or "820 MB".
func tamano(b int64) string {
	if b >= 1<<30 {
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	}
	return fmt.Sprintf("%d MB", b>>20)
}

// arteEp picks a deterministic cover for an episode without a thumbnail.
func arteEp(f FichaVista, t, e int64) string { return arte(f.Title.ID + t*7 + e) }

// plural picks the singular or plural form for n ("1 title", "2 titles").
func plural(n int, uno, varios string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, uno)
	}
	return fmt.Sprintf("%d %s", n, varios)
}

// contenedor returns a short readable name for the ffmpeg format ("mov,mp4,m4a,3gp,3g2,mj2" -> "MP4").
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

// rutaMiniatura is the path of a stored episode thumbnail.
func rutaMiniatura(titleID, temp, ep int64) string {
	return fmt.Sprintf("/img/%d/ep/%dx%d.jpg", titleID, temp, ep)
}

// nombreEpisodio prefers the TMDB title over the one from the file name.
func nombreEpisodio(e EpisodioVista) string {
	if e.Titulo != "" {
		return e.Titulo
	}
	return e.Nombre
}

// aprietan returns the aria-pressed value.
func aprietan(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
