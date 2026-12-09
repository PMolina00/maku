// Package subs extracts the subtitles and fonts of a video into a persistent cache
// in a single ffmpeg pass, so the client can render them.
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

// Pista describes an extracted subtitle track, as the UI needs it.
type Pista struct {
	Idx     int64
	Formato string // "ass" (text; a .vtt also exists) | "sup" (PGS) | "vob" (VobSub, .vob.json)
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
	return "" // the rest: unsupported
}

// Pistas returns the subtitle tracks that Extraer can process.
func Pistas(streams []store.Stream) []Pista {
	var ps []Pista
	for _, s := range streams {
		if f := formato(s.Codec); s.Type == "s" && f != "" {
			ps = append(ps, Pista{s.Idx, f, s.Lang, s.Title, s.Default, s.Forced})
		}
	}
	return ps
}

// nombreFuente returns the sanitized base name of an attachment, or "" if it is not a font.
func nombreFuente(titulo string) string {
	n := filepath.Base(strings.ReplaceAll(titulo, `\`, "/"))
	if n == "." || n == "/" || !slices.Contains(extFuentes, strings.ToLower(filepath.Ext(n))) {
		return ""
	}
	return n
}

// construirArgs builds the ffmpeg command line and also returns the font names it will dump.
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

// versionExtraccion is bumped when what is extracted changes, to regenerate old extractions.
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

// Listo reports whether dir holds a complete extraction of a video with that size and mtime
// and with those same external subtitles.
func Listo(dir string, size, mtime int64, ext []Externo) bool {
	b, err := os.ReadFile(filepath.Join(dir, marcador))
	var e estado
	return err == nil && json.Unmarshal(b, &e) == nil && e.Version == versionExtraccion && e.Size == size && e.Mtime == mtime &&
		slices.Equal(e.Externos, firmas(ext))
}

// Extraer dumps the subtitles and fonts of entrada into dir. It works in a sibling directory
// and renames it at the end, so dir only ever exists complete.
func Extraer(ctx context.Context, ejec *ffrun.Ejecutor, ffmpeg, entrada string, streams []store.Stream, dir string) error {
	fi, err := os.Stat(entrada)
	if err != nil {
		return fmt.Errorf("extracting subtitles: %w", err)
	}
	ext := Externos(entrada)
	tmp := dir + ".tmp"
	_ = os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(filepath.Join(tmp, "fonts"), 0o755); err != nil {
		return fmt.Errorf("extracting subtitles: %w", err)
	}
	args, fuentes := construirArgs(entrada, streams, tmp)
	if args != nil {
		p, err := ejec.Start(ctx, ffrun.Fondo, ffmpeg, args...)
		if err != nil {
			return fmt.Errorf("extracting subtitles from %s: %w", entrada, err)
		}
		// With no outputs ffmpeg exits with an error after dumping the attachments: this is expected.
		if werr := p.Wait(); werr != nil && slices.Contains(args, "-map") {
			return fmt.Errorf("extracting subtitles from %s: %w", entrada, werr)
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("extracting subtitles from %s: %w", entrada, err)
		}
	}
	if err := extraerExternos(ctx, ejec, ffmpeg, ext, tmp); err != nil {
		return err
	}
	// VobSub: without ffmpeg, dumping packets with ffprobe; a failure does not affect the other tracks.
	for _, s := range streams {
		if s.Type == "s" && formato(s.Codec) == "vob" {
			if err := extraerVobSub(ctx, buscarFFprobe(ffmpeg), entrada, s.Idx, tmp); err != nil {
				if ctx.Err() != nil {
					return fmt.Errorf("extracting subtitles from %s: %w", entrada, ctx.Err())
				}
				slog.Warn("could not extract VobSub", "entrada", entrada, "pista", s.Idx, "error", err)
			}
		}
	}
	// Only the fonts that were actually dumped are listed.
	lista := []string{}
	for _, n := range fuentes {
		if _, err := os.Stat(filepath.Join(tmp, "fonts", n)); err == nil {
			lista = append(lista, n)
		}
	}
	// The marker is written last.
	for _, e := range []struct {
		nombre string
		v      any
	}{{"fonts.json", lista}, {marcador, estado{versionExtraccion, fi.Size(), fi.ModTime().UnixNano(), firmas(ext)}}} {
		b, _ := json.Marshal(e.v)
		if err := os.WriteFile(filepath.Join(tmp, e.nombre), b, 0o644); err != nil {
			return fmt.Errorf("extracting subtitles: %w", err)
		}
	}
	return renombrar(tmp, dir)
}

func renombrar(tmp, dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("extracting subtitles: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return fmt.Errorf("extracting subtitles: %w", err)
	}
	if err := os.Rename(tmp, dir); err != nil {
		return fmt.Errorf("extracting subtitles: %w", err)
	}
	return nil
}

// Asegurar extracts into dir only if there is not already a complete extraction of the current version of entrada.
func Asegurar(ctx context.Context, ejec *ffrun.Ejecutor, ffmpeg, entrada string, streams []store.Stream, dir string) error {
	fi, err := os.Stat(entrada)
	if err != nil {
		return fmt.Errorf("extracting subtitles: %w", err)
	}
	if Listo(dir, fi.Size(), fi.ModTime().UnixNano(), Externos(entrada)) {
		return nil
	}
	return Extraer(ctx, ejec, ffmpeg, entrada, streams, dir)
}
