// Package playplan decide, de forma pura, cómo se reproduce un archivo (arquitectura §2).
package playplan

import (
	"strings"

	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/store"
)

// Caps es lo que el navegador declara poder reproducir vía MSE/fMP4.
// Claves de Video: "h264", "hevc", "hevc-10", "av1", "av1-10", "vp9" (las variantes "-10"
// se consultan solo cuando el stream tiene 10 bits o más).
// Claves de Audio: "aac", "opus", "flac", "mp3", "ac3", "eac3".
type Caps struct {
	Video, Audio map[string]bool
}

// Via es la vía de reproducción elegida.
type Via string

const (
	Directo Via = "directo"
	HLS     Via = "hls"
	Externo Via = "externo"
)

// Accion es lo que se hace con una pista de audio.
type Accion string

const (
	Copiar Accion = "copy"
	AFLAC  Accion = "flac"
	AAAC   Accion = "aac"
)

// PlanAudio describe una pista de audio del archivo y su tratamiento.
type PlanAudio struct {
	Idx     int // índice del stream en el archivo
	Accion  Accion
	Codecs  string // CODECS resultante (el del destino si se transcodifica)
	Canales int    // canales de salida
	Lang    string
	Codec   string // códec original del stream
	Title   string
	Default bool
}

// Plan es la decisión de reproducción.
type Plan struct {
	Via    Via
	Video  int // índice del stream de vídeo elegido; -1 si no hay
	Codecs string
	Audios []PlanAudio
	Motivo string
}

// codecs reutiliza la tabla de probe; ante un error devuelve fallback.
func codecs(s store.Stream, fallback string) string {
	c, err := probe.Codecs(probe.Stream{Codec: s.Codec, Perfil: s.Profile, Nivel: s.Level, Bits: s.BitDepth})
	if err != nil {
		return fallback
	}
	return c
}

// clave devuelve la clave de Caps.Video del stream.
func clave(s store.Stream) string {
	// h264-10 (Hi10P) no lo declara ningún navegador: queda como no soportado.
	if s.BitDepth >= 10 && (s.Codec == "av1" || s.Codec == "hevc" || s.Codec == "h264") {
		return s.Codec + "-10"
	}
	return s.Codec
}

// Planificar decide la vía y la acción de cada audio. Función pura.
func Planificar(contenedor string, streams []store.Stream, caps Caps) Plan {
	p := Plan{Via: Externo, Video: -1}
	var vs *store.Stream
	for i := range streams {
		s := streams[i]
		if s.Type == "v" && s.Codec != "mjpeg" && s.Codec != "png" && vs == nil {
			vs = &streams[i]
		}
	}
	if vs == nil {
		p.Motivo = "sin vídeo: abrir en reproductor externo"
		return p
	}
	p.Video = int(vs.Idx)
	if !caps.Video[clave(*vs)] {
		p.Motivo = "vídeo " + clave(*vs) + " no soportado: abrir en reproductor externo"
		return p
	}
	p.Codecs = codecs(*vs, "")
	p.Via = HLS
	transcodifica := ""
	for _, s := range streams {
		if s.Type != "a" {
			continue
		}
		a := PlanAudio{Idx: int(s.Idx), Accion: Copiar, Canales: s.Channels, Lang: s.Lang, Codec: s.Codec, Title: s.Title, Default: s.Default}
		a.Codecs = codecs(s, "mp4a.40.2")
		copiable := s.Codec == "aac" || (caps.Audio[s.Codec] && (s.Codec == "opus" || s.Codec == "flac" ||
			s.Codec == "mp3" || s.Codec == "ac3" || s.Codec == "eac3"))
		if !copiable {
			// FLAC en fMP4 admite hasta 8 canales; con más se reduce a estéreo AAC.
			if caps.Audio["flac"] && s.Channels <= 8 {
				a.Accion, a.Codecs, transcodifica = AFLAC, "fLaC", "FLAC"
			} else {
				a.Accion, a.Codecs, a.Canales, transcodifica = AAAC, "mp4a.40.2", 2, "AAC"
			}
		}
		p.Audios = append(p.Audios, a)
	}
	p.Motivo = "COPY"
	if transcodifica != "" {
		p.Motivo = "COPY / AUDIO→" + transcodifica
	} else if len(p.Audios) == 1 && strings.Contains(contenedor, "mp4") {
		p.Via = Directo
		p.Motivo = "DIRECTO"
	}
	return p
}
