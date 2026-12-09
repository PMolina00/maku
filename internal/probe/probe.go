// Package probe runs ffprobe and converts its output into MediaInfo, and generates the CODECS
// strings (RFC 6381) the HLS manifest needs.
package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// Tipo is the stream type.
type Tipo string

const (
	Video     Tipo = "video"
	Audio     Tipo = "audio"
	Subtitulo Tipo = "subtitle"
	Adjunto   Tipo = "attachment"
)

// Stream describes a track of the container.
type Stream struct {
	Indice   int
	Tipo     Tipo
	Codec    string
	Perfil   string
	Nivel    int
	Bits     int // bit depth (0 if unknown)
	Alto     int // height in pixels (0 if unknown or not video)
	Canales  int
	Idioma   string
	Titulo   string
	Default  bool
	Forced   bool
	Archivo  string // attachments only: file name
	Mimetype string // attachments only
}

// MediaInfo is the result of probing a file.
type MediaInfo struct {
	Contenedor string
	Duracion   float64 // seconds
	Streams    []Stream
}

type jsonProbe struct {
	Format struct {
		Nombre   string `json:"format_name"`
		Duracion string `json:"duration"`
	} `json:"format"`
	Streams []struct {
		Indice      int               `json:"index"`
		Tipo        string            `json:"codec_type"`
		Codec       string            `json:"codec_name"`
		Perfil      string            `json:"profile"`
		Nivel       int               `json:"level"`
		Alto        int               `json:"height"`
		BitsRaw     string            `json:"bits_per_raw_sample"`
		PixFmt      string            `json:"pix_fmt"`
		Canales     int               `json:"channels"`
		Tags        map[string]string `json:"tags"`
		Disposicion map[string]int    `json:"disposition"`
	} `json:"streams"`
}

// Parsear converts the JSON output of `ffprobe -print_format json -show_format -show_streams`.
func Parsear(datos []byte) (*MediaInfo, error) {
	var j jsonProbe
	if err := json.Unmarshal(datos, &j); err != nil {
		return nil, fmt.Errorf("probe: invalid ffprobe JSON: %w", err)
	}
	mi := &MediaInfo{Contenedor: j.Format.Nombre}
	if j.Format.Duracion != "" {
		d, err := strconv.ParseFloat(j.Format.Duracion, 64)
		if err != nil {
			return nil, fmt.Errorf("probe: invalid duration %q: %w", j.Format.Duracion, err)
		}
		mi.Duracion = d
	}
	for _, s := range j.Streams {
		st := Stream{
			Indice: s.Indice, Tipo: Tipo(s.Tipo), Codec: s.Codec, Perfil: s.Perfil,
			Nivel: s.Nivel, Alto: s.Alto, Bits: bitsDe(s.BitsRaw, s.PixFmt), Canales: s.Canales,
			Idioma: s.Tags["language"], Titulo: s.Tags["title"],
			Default: s.Disposicion["default"] == 1, Forced: s.Disposicion["forced"] == 1,
		}
		if st.Tipo == Adjunto {
			st.Archivo, st.Mimetype = s.Tags["filename"], s.Tags["mimetype"]
		}
		mi.Streams = append(mi.Streams, st)
	}
	return mi, nil
}

// bitsDe uses bits_per_raw_sample and, if missing, infers the depth from pix_fmt (yuv420p10le).
func bitsDe(raw, pixFmt string) int {
	if n, err := strconv.Atoi(raw); err == nil && n > 0 {
		return n
	}
	for _, b := range []int{12, 10} {
		if strings.Contains(pixFmt, "p"+strconv.Itoa(b)) {
			return b
		}
	}
	if pixFmt != "" {
		return 8
	}
	return 0
}

// Ejecutar runs ffprobe (configurable path) on a file and returns its MediaInfo.
func Ejecutar(ctx context.Context, ffprobe, archivo string) (*MediaInfo, error) {
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-print_format", "json",
		"-show_format", "-show_streams", archivo)
	salida, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("probe: ffprobe on %q: %w", archivo, err)
	}
	return Parsear(salida)
}
