// Package subs extrae a una caché persistente los subtítulos y fuentes de un vídeo
// en una sola pasada de ffmpeg, para que el cliente los renderice (arquitectura §4).
package subs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/store"
)

const marcador = "listo.json"

var extFuentes = []string{".ttf", ".otf", ".ttc", ".woff", ".woff2"}

// Pista describe una pista de subtítulos extraída, tal como la necesita la UI.
type Pista struct {
	Idx     int64
	Formato string // "ass" (texto; también hay .vtt) | "sup" (PGS) | "vob" (VobSub, .vob.json)
	Lang    string
	Title   string
	Default bool
	Forced  bool
}

func formato(codec string) string {
	switch codec {
	case "ass", "ssa", "subrip", "srt", "mov_text", "webvtt":
		return "ass"
	case "hdmv_pgs_subtitle":
		return "sup"
	case "dvd_subtitle":
		return "vob"
	}
	return "" // el resto: no soportados
}

// Pistas devuelve las pistas de subtítulos que Extraer sabe procesar.
func Pistas(streams []store.Stream) []Pista {
	var ps []Pista
	for _, s := range streams {
		if f := formato(s.Codec); s.Type == "s" && f != "" {
			ps = append(ps, Pista{s.Idx, f, s.Lang, s.Title, s.Default, s.Forced})
		}
	}
	return ps
}

// nombreFuente devuelve el nombre base saneado de un adjunto, o "" si no es una fuente.
func nombreFuente(titulo string) string {
	n := filepath.Base(strings.ReplaceAll(titulo, `\`, "/"))
	if n == "." || n == "/" || !slices.Contains(extFuentes, strings.ToLower(filepath.Ext(n))) {
		return ""
	}
	return n
}

// construirArgs arma la línea de ffmpeg y devuelve también los nombres de fuentes que volcará.
func construirArgs(entrada string, streams []store.Stream, tmp string) (args, fuentes []string) {
	var sal []string
	for _, s := range streams {
		i := strconv.FormatInt(s.Idx, 10)
		if s.Type == "att" {
			if n := nombreFuente(s.Title); n != "" && !slices.Contains(fuentes, n) {
				fuentes = append(fuentes, n)
				args = append(args, "-dump_attachment:"+i, filepath.Join(tmp, "fonts", n))
			}
		} else if s.Type == "s" {
			switch formato(s.Codec) {
			case "ass":
				sal = append(sal, "-map", "0:"+i, "-c:s", "ass", filepath.Join(tmp, i+".ass"),
					"-map", "0:"+i, "-c:s", "webvtt", filepath.Join(tmp, i+".vtt"))
			case "sup":
				sal = append(sal, "-map", "0:"+i, "-c:s", "copy", "-f", "sup", filepath.Join(tmp, i+".sup"))
			}
		}
	}
	if len(args) == 0 && len(sal) == 0 {
		return nil, nil
	}
	return append(append([]string{"-v", "error", "-y"}, args...), append([]string{"-i", entrada}, sal...)...), fuentes
}

type firmaExt struct {
	Nombre      string
	Size, Mtime int64
}

// versionExtraccion sube cuando cambia lo que se extrae, para regenerar extracciones antiguas.
const versionExtraccion = 2

type estado struct {
	Version     int
	Size, Mtime int64
	Externos    []firmaExt
}

func firmas(ext []Externo) []firmaExt {
	out := []firmaExt{}
	for _, e := range ext {
		out = append(out, firmaExt{filepath.Base(e.Ruta), e.Size, e.Mtime})
	}
	return out
}

// Listo indica si dir contiene una extracción completa de un vídeo con ese tamaño y mtime
// y con esos mismos subtítulos externos.
func Listo(dir string, size, mtime int64, ext []Externo) bool {
	b, err := os.ReadFile(filepath.Join(dir, marcador))
	var e estado
	return err == nil && json.Unmarshal(b, &e) == nil && e.Version == versionExtraccion && e.Size == size && e.Mtime == mtime &&
		slices.Equal(e.Externos, firmas(ext))
}

// Extraer vuelca subtítulos y fuentes de entrada en dir. Trabaja en un directorio hermano
// y lo renombra al final, de modo que dir solo existe completo.
func Extraer(ctx context.Context, ejec *ffrun.Ejecutor, ffmpeg, entrada string, streams []store.Stream, dir string) error {
	fi, err := os.Stat(entrada)
	if err != nil {
		return fmt.Errorf("extraer subtítulos: %w", err)
	}
	ext := Externos(entrada)
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(filepath.Join(tmp, "fonts"), 0o755); err != nil {
		return fmt.Errorf("extraer subtítulos: %w", err)
	}
	args, fuentes := construirArgs(entrada, streams, tmp)
	if args != nil {
		p, err := ejec.Start(ctx, ffrun.Fondo, ffmpeg, args...)
		if err != nil {
			return fmt.Errorf("extraer subtítulos de %s: %w", entrada, err)
		}
		// Sin salidas ffmpeg termina con error tras volcar los adjuntos: es lo esperado.
		if werr := p.Wait(); werr != nil && slices.Contains(args, "-map") {
			return fmt.Errorf("extraer subtítulos de %s: %w", entrada, werr)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("extraer subtítulos de %s: %w", entrada, err)
		}
	}
	if err := extraerExternos(ctx, ejec, ffmpeg, ext, tmp); err != nil {
		return err
	}
	// VobSub: sin ffmpeg, volcando paquetes con ffprobe; un fallo no afecta al resto de pistas.
	for _, s := range streams {
		if s.Type == "s" && formato(s.Codec) == "vob" {
			if err := extraerVobSub(ctx, buscarFFprobe(ffmpeg), entrada, s.Idx, tmp); err != nil {
				if ctx.Err() != nil {
					return fmt.Errorf("extraer subtítulos de %s: %w", entrada, ctx.Err())
				}
				slog.Warn("no se pudo extraer VobSub", "entrada", entrada, "pista", s.Idx, "error", err)
			}
		}
	}
	// Solo se listan las fuentes que realmente se volcaron.
	lista := []string{}
	for _, n := range fuentes {
		if _, err := os.Stat(filepath.Join(tmp, "fonts", n)); err == nil {
			lista = append(lista, n)
		}
	}
	// El marcador se escribe el último.
	for _, e := range []struct {
		nombre string
		v      any
	}{{"fonts.json", lista}, {marcador, estado{versionExtraccion, fi.Size(), fi.ModTime().UnixNano(), firmas(ext)}}} {
		b, _ := json.Marshal(e.v)
		if err := os.WriteFile(filepath.Join(tmp, e.nombre), b, 0o644); err != nil {
			return fmt.Errorf("extraer subtítulos: %w", err)
		}
	}
	return renombrar(tmp, dir)
}

func renombrar(tmp, dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("extraer subtítulos: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("extraer subtítulos: %w", err)
	}
	if err := os.Rename(tmp, dir); err != nil {
		return fmt.Errorf("extraer subtítulos: %w", err)
	}
	return nil
}

// Asegurar extrae en dir solo si no hay ya una extracción completa de la versión actual de entrada.
func Asegurar(ctx context.Context, ejec *ffrun.Ejecutor, ffmpeg, entrada string, streams []store.Stream, dir string) error {
	fi, err := os.Stat(entrada)
	if err != nil {
		return fmt.Errorf("extraer subtítulos: %w", err)
	}
	if Listo(dir, fi.Size(), fi.ModTime().UnixNano(), Externos(entrada)) {
		return nil
	}
	return Extraer(ctx, ejec, ffmpeg, entrada, streams, dir)
}
