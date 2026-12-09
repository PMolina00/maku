// Package hls generates HLS playlists and manipulates the fMP4 boxes needed to serve
// segments produced by different ffmpeg processes. It is pure: no I/O.
package hls

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/playplan"
)

// BandwidthPorDefecto is used in Master when the bitrate is unknown.
const BandwidthPorDefecto = 5_000_000

// saneo strips quotes and line breaks, which would break the playlist attributes.
func saneo(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\"", "", "\r", " ", "\n", " ").Replace(s))
}

// Master generates the master playlist: one video variant and a single EXT-X-MEDIA, that of audio
// track sel (position in p.Audios; out of range = the default). A single audio per master makes
// CODECS describe the SourceBuffer; switching tracks means reloading with another sel.
// bps is the total bitrate in bits/s (0 = BandwidthPorDefecto).
func Master(p playplan.Plan, bps, sel int) string {
	if bps <= 0 {
		bps = BandwidthPorDefecto
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	if sel < 0 || sel >= len(p.Audios) { // the audio marked default or, if none, the first
		sel = 0
		for i := len(p.Audios) - 1; i >= 0; i-- {
			if p.Audios[i].Default {
				sel = i
			}
		}
	}
	codecs := p.Codecs
	if len(p.Audios) > 0 {
		a := p.Audios[sel]
		nombre := saneo(a.Title)
		if nombre == "" {
			nombre = strings.ToUpper(saneo(a.Lang))
		}
		if nombre == "" {
			nombre = "Track " + strconv.Itoa(sel+1)
		}
		fmt.Fprintf(&b, "#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID=\"aud\",NAME=\"%s\"", nombre)
		if l := saneo(a.Lang); l != "" {
			fmt.Fprintf(&b, ",LANGUAGE=\"%s\"", l)
		}
		b.WriteString(",DEFAULT=YES,AUTOSELECT=YES")
		if a.Canales > 0 {
			fmt.Fprintf(&b, ",CHANNELS=\"%d\"", a.Canales)
		}
		fmt.Fprintf(&b, ",URI=\"a%d.m3u8\"\n", sel)
		codecs += "," + a.Codecs
	}
	fmt.Fprintf(&b, "#EXT-X-STREAM-INF:BANDWIDTH=%d,CODECS=\"%s\"", bps, codecs)
	if len(p.Audios) > 0 {
		b.WriteString(",AUDIO=\"aud\"")
	}
	b.WriteString("\nv.m3u8\n")
	return b.String()
}

// Media generates the VOD playlist of a rendition from its segment starts (s)
// and the total duration. prefijo is the relative directory ("v", "a0"...) of init.mp4 and <n>.m4s.
func Media(inicios []float64, total float64, prefijo string) string {
	durs := make([]float64, len(inicios))
	maximo := 0.0
	for i, ini := range inicios {
		fin := total
		if i+1 < len(inicios) {
			fin = inicios[i+1]
		}
		durs[i] = fin - ini
		maximo = math.Max(maximo, durs[i])
	}
	var b strings.Builder
	fmt.Fprintf(&b, "#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-TARGETDURATION:%d\n#EXT-X-PLAYLIST-TYPE:VOD\n", int(math.Ceil(maximo)))
	fmt.Fprintf(&b, "#EXT-X-MAP:URI=\"%s/init.mp4\"\n", prefijo)
	for i, d := range durs {
		fmt.Fprintf(&b, "#EXTINF:%.3f,\n%s/%d.m4s\n", d, prefijo, i)
	}
	b.WriteString("#EXT-X-ENDLIST\n")
	return b.String()
}

// IniciosAudio returns the starts 0, paso, 2·paso... (< total) of the audio rendition.
func IniciosAudio(total, paso float64) []float64 {
	var r []float64
	for i := 0; paso > 0 && float64(i)*paso < total; i++ {
		r = append(r, float64(i)*paso)
	}
	return r
}
