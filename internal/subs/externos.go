package subs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/PMolina00/maku/internal/ffrun"
)

// IdxExterno es el primer índice de las pistas externas (no choca con índices de stream).
const IdxExterno = 1000

var extExternos = map[string]bool{".srt": true, ".ass": true, ".ssa": true, ".vtt": true}

var iso2a3 = map[string]string{"es": "spa", "en": "eng", "ja": "jpn", "fr": "fre", "de": "ger", "it": "ita", "pt": "por", "ko": "kor", "zh": "chi", "ru": "rus"}

// regionesLatinas son las regiones (tras "es-") que se devuelven como español latino "es-419".
var regionesLatinas = map[string]bool{"419": true, "la": true, "mx": true, "ar": true, "co": true, "cl": true, "pe": true, "ve": true,
	"ec": true, "bo": true, "py": true, "uy": true, "cr": true, "pa": true, "gt": true, "sv": true, "hn": true, "ni": true,
	"do": true, "cu": true, "pr": true, "us": true}

// idiomaSufijo normaliza un sufijo de idioma (en minúsculas) y devuelve "" si no lo es. Tabla:
// es-MX/es-419/es-LA/es-AR/es-<país americano>/lat/spl -> es-419; es, es-ES, spa, esp -> spa;
// pt-BR -> pt-BR; otro xx-YY -> idioma base normalizado (2 letras a ISO 639-2); 3 letras -> tal cual.
func idiomaSufijo(p string) string {
	p = strings.ReplaceAll(p, "_", "-")
	base, region, _ := strings.Cut(p, "-")
	switch {
	case p == "lat" || p == "spl":
		return "es-419"
	case p == "esp":
		return "spa"
	case base == "es" && regionesLatinas[region]:
		return "es-419"
	case base == "pt" && region == "br":
		return "pt-BR"
	case len(base) == 2 && iso2a3[base] != "" && len(region) <= 3:
		return iso2a3[base]
	case len(p) == 3:
		return p
	}
	return ""
}

// Externo es un subtítulo suelto junto al vídeo; su índice es IdxExterno + su posición en la lista.
type Externo struct {
	Ruta    string
	Idioma  string
	Forzado bool
	Sordos  bool // marcado hi/sdh/cc
	Size    int64
	Mtime   int64
}

// Titulo es el texto que se muestra en el selector.
func (e Externo) Titulo() string {
	t := "Externo"
	if e.Sordos {
		t += " · para sordos"
	}
	if e.Forzado {
		t += " · forzado"
	}
	return t
}

// Externos lista, en orden alfabético, los subtítulos del mismo directorio y nombre base que el vídeo.
func Externos(video string) []Externo {
	dir := filepath.Dir(video)
	base := strings.TrimSuffix(filepath.Base(video), filepath.Ext(video))
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []Externo
	for _, de := range ents {
		n := de.Name()
		ext := filepath.Ext(n)
		stem := strings.TrimSuffix(n, ext)
		if de.IsDir() || !extExternos[strings.ToLower(ext)] || len(stem) < len(base) || !strings.EqualFold(stem[:len(base)], base) {
			continue
		}
		resto := stem[len(base):]
		if resto != "" && resto[0] != '.' {
			continue
		}
		e := Externo{Ruta: filepath.Join(dir, n), Idioma: "und"}
		for _, p := range strings.Split(strings.ToLower(resto), ".") {
			switch {
			case p == "forced" || p == "forzado":
				e.Forzado = true
			case p == "hi" || p == "sdh" || p == "cc":
				e.Sordos = true
			case e.Idioma == "und":
				if l := idiomaSufijo(p); l != "" {
					e.Idioma = l
				}
			}
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		e.Size, e.Mtime = fi.Size(), fi.ModTime().UnixNano()
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Ruta < out[j].Ruta })
	return out
}

// extraerExternos convierte cada externo a {idx}.ass y {idx}.vtt en tmp; los que fallen se ignoran.
func extraerExternos(ctx context.Context, ejec *ffrun.Ejecutor, ffmpeg string, ext []Externo, tmp string) error {
	for k, e := range ext {
		i := strconv.Itoa(IdxExterno + k)
		args := []string{"-v", "error", "-y"}
		if b, err := os.ReadFile(e.Ruta); err == nil && !utf8.Valid(b) {
			args = append(args, "-sub_charenc", "WINDOWS-1252")
		}
		args = append(args, "-i", e.Ruta, "-map", "0:s:0", "-c:s", "ass", filepath.Join(tmp, i+".ass"),
			"-map", "0:s:0", "-c:s", "webvtt", filepath.Join(tmp, i+".vtt"))
		p, err := ejec.Start(ctx, ffrun.Fondo, ffmpeg, args...)
		if err == nil {
			err = p.Wait()
		}
		if cerr := ctx.Err(); cerr != nil {
			return fmt.Errorf("extraer subtítulo externo %s: %w", e.Ruta, cerr)
		}
		if err != nil { // se ignora este externo; no se deja a medias
			_ = os.Remove(filepath.Join(tmp, i+".ass"))
			_ = os.Remove(filepath.Join(tmp, i+".vtt"))
		}
	}
	return nil
}
