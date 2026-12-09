// Package playplan decides, as a pure function, how a file is played.
package playplan

import (
	"strings"

	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/store"
)

// Caps is what the browser declares it can play via MSE/fMP4.
// Video keys: "h264", "hevc", "hevc-10", "av1", "av1-10", "vp9" (the "-10" variants
// are consulted only when the stream is 10-bit or deeper).
// Audio keys: "aac", "opus", "flac", "mp3", "ac3", "eac3".
type Caps struct {
	Video, Audio map[string]bool
}

// Via is the chosen playback route.
type Via string

const (
	Directo Via = "directo"
	HLS     Via = "hls"
	Externo Via = "externo"
)

// Accion is what is done with an audio track.
type Accion string

const (
	Copiar Accion = "copy"
	AFLAC  Accion = "flac"
	AAAC   Accion = "aac"
)

// PlanAudio describes an audio track of the file and how it is handled.
type PlanAudio struct {
	Idx     int // stream index in the file
	Accion  Accion
	Codecs  string // resulting CODECS (the target's if transcoded)
	Canales int    // output channels
	Lang    string
	Codec   string // original codec of the stream
	Title   string
	Default bool
}

// Plan is the playback decision.
type Plan struct {
	Via    Via
	Video  int // index of the chosen video stream; -1 if none
	Codecs string
	Audios []PlanAudio
	Motivo string
}

// codecs reuses the probe table; on error it returns fallback.
func codecs(s store.Stream, fallback string) string {
	c, err := probe.Codecs(probe.Stream{Codec: s.Codec, Perfil: s.Profile, Nivel: s.Level, Bits: s.BitDepth})
	if err != nil {
		return fallback
	}
	return c
}

// clave returns the stream's Caps.Video key.
func clave(s store.Stream) string {
	// No browser declares h264-10 (Hi10P): it stays unsupported.
	if s.BitDepth >= 10 && (s.Codec == "av1" || s.Codec == "hevc" || s.Codec == "h264") {
		return s.Codec + "-10"
	}
	return s.Codec
}

// Planificar decides the route and the action for each audio. Pure function.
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
		p.Motivo = "no video: open in an external player"
		return p
	}
	p.Video = int(vs.Idx)
	if !caps.Video[clave(*vs)] {
		p.Motivo = "video " + clave(*vs) + " not supported: open in an external player"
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
			// FLAC in fMP4 supports up to 8 channels; with more it is reduced to stereo AAC.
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
