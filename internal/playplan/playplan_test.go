package playplan

import (
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

func v(idx int64, codec string, bits int) store.Stream {
	return store.Stream{Idx: idx, Type: "v", Codec: codec, Profile: "High", Level: 40, BitDepth: bits}
}

func aac(idx int64, lang string) store.Stream {
	return store.Stream{Idx: idx, Type: "a", Codec: "aac", Profile: "LC", Channels: 2, Lang: lang}
}

func au(idx int64, codec string, ch int) store.Stream {
	return store.Stream{Idx: idx, Type: "a", Codec: codec, Channels: ch}
}

func caps(video []string, audio ...string) Caps {
	c := Caps{Video: map[string]bool{}, Audio: map[string]bool{}}
	for _, k := range video {
		c.Video[k] = true
	}
	for _, k := range audio {
		c.Audio[k] = true
	}
	return c
}

func TestPlanificar(t *testing.T) {
	const mp4, mkv = "mov,mp4,m4a,3gp,3g2,mj2", "matroska,webm"
	h := []string{"h264"}
	tabla := []struct {
		nombre, cont string
		st           []store.Stream
		caps         Caps
		via          Via
		acc          []Accion
		cod          []string
		video        int
	}{
		{"mp4 1 aac", mp4, []store.Stream{v(0, "h264", 8), aac(1, "")}, caps(h), Directo, []Accion{Copiar}, []string{"mp4a.40.2"}, 0},
		{"mp4 2 aac", mp4, []store.Stream{v(0, "h264", 8), aac(1, ""), aac(2, "")}, caps(h), HLS, []Accion{Copiar, Copiar}, []string{"mp4a.40.2", "mp4a.40.2"}, 0},
		{"ac3 to flac", mkv, []store.Stream{v(0, "h264", 8), aac(1, "jpn"), au(2, "ac3", 6)}, caps(h, "flac"), HLS, []Accion{Copiar, AFLAC}, []string{"mp4a.40.2", "fLaC"}, 0},
		{"ac3 to aac", mkv, []store.Stream{v(0, "h264", 8), aac(1, "jpn"), au(2, "ac3", 6)}, caps(h), HLS, []Accion{Copiar, AAAC}, []string{"mp4a.40.2", "mp4a.40.2"}, 0},
		{"av1 10 supported", mkv, []store.Stream{{Idx: 0, Type: "v", Codec: "av1", Profile: "Main", Level: 8, BitDepth: 10}, au(1, "opus", 6)}, caps([]string{"av1", "av1-10"}, "opus"), HLS, []Accion{Copiar}, []string{"opus"}, 0},
		{"av1 10 unsupported", mkv, []store.Stream{{Idx: 0, Type: "v", Codec: "av1", Profile: "Main", Level: 8, BitDepth: 10}, au(1, "opus", 6)}, caps([]string{"av1"}, "opus"), Externo, nil, nil, 0},
		{"truehd", mkv, []store.Stream{v(0, "h264", 8), au(1, "truehd", 8)}, caps(h, "flac", "ac3", "eac3", "opus"), HLS, []Accion{AFLAC}, []string{"fLaC"}, 0},
		{"avi mpeg4", "avi", []store.Stream{v(0, "mpeg4", 8), au(1, "mp3", 2)}, caps(h, "mp3"), Externo, nil, nil, 0},
		{"hevc unsupported", mkv, []store.Stream{v(0, "hevc", 8), aac(1, "")}, caps(h), Externo, nil, nil, 0},
		{"mjpeg cover", mkv, []store.Stream{{Idx: 0, Type: "v", Codec: "mjpeg"}, v(1, "h264", 8), aac(2, "")}, caps(h), HLS, []Accion{Copiar}, []string{"mp4a.40.2"}, 1},
	}
	for _, tc := range tabla {
		t.Run(tc.nombre, func(t *testing.T) {
			p := Planificar(tc.cont, tc.st, tc.caps)
			if p.Via != tc.via || p.Video != tc.video || len(p.Audios) != len(tc.acc) || p.Motivo == "" {
				t.Fatalf("unexpected plan: %+v", p)
			}
			for i, a := range p.Audios {
				if a.Accion != tc.acc[i] || a.Codecs != tc.cod[i] {
					t.Errorf("audio %d: %+v, want %s %s", i, a, tc.acc[i], tc.cod[i])
				}
			}
		})
	}
	// Output channels: FLAC keeps 6, AAC drops to 2.
	if a := Planificar(mkv, []store.Stream{v(0, "h264", 8), au(1, "ac3", 6)}, caps(h, "flac")).Audios[0]; a.Canales != 6 {
		t.Errorf("flac channels = %d", a.Canales)
	}
	if a := Planificar(mkv, []store.Stream{v(0, "h264", 8), au(1, "ac3", 6)}, caps(h)).Audios[0]; a.Canales != 2 {
		t.Errorf("aac channels = %d", a.Canales)
	}
}

// Uncommon audio: copy only if it is AAC, or the client declares it and it is copyable to fMP4; otherwise
// FLAC when the client declares flac (up to 8 channels), with stereo AAC as a fallback.
func TestAccionAudioRaro(t *testing.T) {
	h := []string{"h264"}
	tabla := []struct {
		codec string
		ch    int
		caps  Caps
		acc   Accion
		cod   string
	}{
		{"dts", 6, caps(h, "flac"), AFLAC, "fLaC"},
		{"dts", 6, caps(h), AAAC, "mp4a.40.2"},
		{"truehd", 8, caps(h, "flac"), AFLAC, "fLaC"},
		{"truehd", 8, caps(h), AAAC, "mp4a.40.2"},
		{"pcm_s16le", 2, caps(h, "flac"), AFLAC, "fLaC"},
		{"pcm_s24le", 2, caps(h), AAAC, "mp4a.40.2"},
		{"vorbis", 2, caps(h, "flac"), AFLAC, "fLaC"},
		{"wmav2", 2, caps(h), AAAC, "mp4a.40.2"},
		{"mp2", 2, caps(h, "flac"), AFLAC, "fLaC"},
		{"alac", 2, caps(h), AAAC, "mp4a.40.2"},
		{"eac3", 6, caps(h, "flac"), AFLAC, "fLaC"},
		{"eac3", 6, caps(h), AAAC, "mp4a.40.2"},
		{"eac3", 6, caps(h, "eac3"), Copiar, "ec-3"},
		{"opus", 2, caps(h, "opus"), Copiar, "opus"},
		{"opus", 2, caps(h), AAAC, "mp4a.40.2"},
		{"flac", 2, caps(h, "flac"), Copiar, "fLaC"},
		{"flac", 2, caps(h), AAAC, "mp4a.40.2"},
		{"mp3", 2, caps(h, "mp3"), Copiar, "mp3"},
		{"mp3", 2, caps(h, "flac"), AFLAC, "fLaC"},
		{"ac3", 6, caps(h, "ac3"), Copiar, "ac-3"},
		{"ac3", 6, caps(h), AAAC, "mp4a.40.2"},
		{"dts", 12, caps(h, "flac"), AAAC, "mp4a.40.2"}, // more than 8 channels: does not fit in FLAC
	}
	for _, c := range tabla {
		p := Planificar("matroska,webm", []store.Stream{v(0, "h264", 8), au(1, c.codec, c.ch)}, c.caps)
		a := p.Audios[0]
		if a.Accion != c.acc || a.Codecs != c.cod {
			t.Errorf("%s (%d ch): %s/%s, want %s/%s", c.codec, c.ch, a.Accion, a.Codecs, c.acc, c.cod)
		}
		if c.acc == AFLAC && a.Canales != c.ch || c.acc == AAAC && a.Canales != 2 {
			t.Errorf("%s: output channels %d", c.codec, a.Canales)
		}
	}
}

func TestH264DiezBitsNoSoportado(t *testing.T) {
	c := caps([]string{"h264"}, "aac")
	if p := Planificar("matroska,webm", []store.Stream{v(0, "h264", 10), aac(1, "jpn")}, c); p.Via != Externo || p.Video != 0 {
		t.Errorf("10-bit h264: route %s, video %d (expected Externo with video 0)", p.Via, p.Video)
	}
	if p := Planificar("matroska,webm", []store.Stream{v(0, "h264", 8), aac(1, "jpn")}, c); p.Via != HLS {
		t.Errorf("8-bit h264: route %s", p.Via)
	}
}
