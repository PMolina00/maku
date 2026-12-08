package scan

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/subs"

	"github.com/PMolina00/maku/internal/keyframes"
	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/store"
)

var tipos = map[probe.Tipo]string{probe.Video: "v", probe.Audio: "a", probe.Subtitulo: "s", probe.Adjunto: "att"}

// Preparar es la fase rápida: sondea con ffprobe, uno a uno y los más recientes primero, los files
// sin preparar, guarda sus streams y un índice de keyframes por saltos. Un archivo ilegible se
// cuenta en errores y queda sin preparar. No extrae subtítulos. Respeta la cancelación de ctx.
func Preparar(ctx context.Context, st *store.Store, ffprobe string) (preparados, errores int, err error) {
	return preparar(ctx, st, ffprobe, nil)
}

// OpcionesSubs activa la extracción de subtítulos y fuentes (M-18).
type OpcionesSubs struct {
	Ejecutor *ffrun.Ejecutor
	FFmpeg   string
	Dir      string // directorio base; cada archivo usa <Dir>/<fileID>
}

// PrepararConSubs es la fase rápida (Preparar) seguida, si subs no es nil, de la lenta (extracción
// de subtítulos y fuentes). Un fallo de extracción cuenta como error pero no desprepara el archivo.
func PrepararConSubs(ctx context.Context, st *store.Store, ffprobe string, subs *OpcionesSubs) (preparados, errores int, err error) {
	preparados, errores, err = preparar(ctx, st, ffprobe, nil)
	if err != nil || subs == nil {
		return preparados, errores, err
	}
	e, err := extraerTodos(ctx, st, subs, nil)
	return preparados, errores + e, err
}

func preparar(ctx context.Context, st *store.Store, ffprobe string, rs *rastro) (preparados, errores int, err error) {
	files, err := st.FilesSinPreparar()
	if err != nil {
		return 0, 0, err
	}
	rs.fase(FasePreparando, len(files))
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return preparados, errores, fmt.Errorf("preparar: %w", err)
		}
		rs.actual(f.Path)
		mi, perr := probe.Ejecutar(ctx, ffprobe, f.Path)
		if perr != nil {
			errores++
			rs.fallo(f.Path, perr)
			rs.hecho()
			continue
		}
		if err := st.GuardarSondeo(f.ID, mi.Duracion, mi.Contenedor, aStreams(mi.Streams)); err != nil {
			return preparados, errores, err
		}
		preparados++
		if tieneVideo(mi.Streams) {
			// Un fallo al indexar no impide que quede preparado: se recalculará al reproducir.
			if kerr := indexar(ctx, st, ffprobe, f, mi.Duracion); kerr != nil {
				errores++
				rs.fallo(f.Path, kerr)
			}
		}
		rs.hecho()
	}
	return preparados, errores, nil
}

// indexar guarda el índice de keyframes por saltos; si no es fiable usa el índice completo.
func indexar(ctx context.Context, st *store.Store, ffprobe string, f store.File, duracion float64) error {
	var kf []float64
	var err error
	if duracion > 0 {
		kf, err = keyframes.IndexarRapido(ctx, ffprobe, f.Path, duracion)
	}
	if duracion <= 0 || errors.Is(err, keyframes.ErrIndiceRapido) {
		kf, err = keyframes.Indexar(ctx, ffprobe, f.Path)
	}
	if err == nil {
		err = st.GuardarKeyframes(f.ID, keyframes.Codificar(kf))
	}
	return err
}

// extraerTodos es la fase lenta: extrae subtítulos y fuentes de los archivos preparados, los más
// recientes primero y uno a uno. Devuelve los errores por archivo; solo aborta por ctx o por la base.
func extraerTodos(ctx context.Context, st *store.Store, o *OpcionesSubs, rs *rastro) (errores int, err error) {
	files, err := st.FilesPreparados()
	if err != nil {
		return 0, err
	}
	rs.fase(FaseSubtitulos, len(files))
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return errores, fmt.Errorf("extraer subtítulos: %w", err)
		}
		rs.actual(f.Path)
		streams, err := st.StreamsDeFile(f.ID)
		if err != nil {
			return errores, err
		}
		if eerr := extraerSubs(ctx, f, streams, o); eerr != nil {
			errores++
			rs.fallo(f.Path, eerr)
		}
		rs.hecho()
	}
	return errores, nil
}

func tieneVideo(ps []probe.Stream) bool {
	for _, p := range ps {
		if p.Tipo == probe.Video {
			return true
		}
	}
	return false
}

// aStreams convierte los streams de probe a los del store. De un adjunto se guarda
// su nombre de archivo en Title si no tiene título.
func aStreams(ps []probe.Stream) []store.Stream {
	var out []store.Stream
	for _, p := range ps {
		t, ok := tipos[p.Tipo]
		if !ok {
			continue // p. ej. "data": no interesa
		}
		x := store.Stream{Idx: int64(p.Indice), Type: t, Codec: p.Codec, Profile: p.Perfil,
			Level: p.Nivel, Height: p.Alto, BitDepth: p.Bits, Channels: p.Canales, Lang: p.Idioma,
			Title: p.Titulo, Default: p.Default, Forced: p.Forced}
		if t == "att" && x.Title == "" {
			x.Title = p.Archivo
		}
		out = append(out, x)
	}
	return out
}

// extraerSubs extrae subtítulos y fuentes si el archivo los tiene y no están ya extraídos.
func extraerSubs(ctx context.Context, f store.File, streams []store.Stream, o *OpcionesSubs) error {
	hay := false
	for _, s := range streams {
		hay = hay || s.Type == "s" || s.Type == "att"
	}
	if !hay && len(subs.Externos(f.Path)) == 0 {
		return nil
	}
	dir := filepath.Join(o.Dir, strconv.FormatInt(f.ID, 10))
	return subs.Asegurar(ctx, o.Ejecutor, o.FFmpeg, f.Path, streams, dir)
}
