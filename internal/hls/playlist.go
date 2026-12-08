// Package hls genera las playlists HLS y manipula las cajas fMP4 necesarias para servir
// segmentos producidos por procesos ffmpeg distintos (arquitectura §3). Es puro: sin E/S.
package hls

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/PMolina00/maku/internal/playplan"
)

// BandwidthPorDefecto se usa en Master cuando no se conoce el bitrate.
const BandwidthPorDefecto = 5_000_000

// saneo quita comillas y saltos de línea, que romperían los atributos de la playlist.
func saneo(s string) string {
	return strings.TrimSpace(strings.NewReplacer("\"", "", "\r", " ", "\n", " ").Replace(s))
}

// Master genera la playlist maestra: una variante de vídeo y un único EXT-X-MEDIA, el de la pista
// de audio sel (posición en p.Audios; fuera de rango = la default). Un solo audio por master hace
// que CODECS describa el SourceBuffer; cambiar de pista es recargar con otro sel.
// bps es el bitrate total en bits/s (0 = BandwidthPorDefecto).
func Master(p playplan.Plan, bps, sel int) string {
	if bps <= 0 {
		bps = BandwidthPorDefecto
	}
	var b strings.Builder
	b.WriteString("#EXTM3U\n#EXT-X-VERSION:7\n#EXT-X-INDEPENDENT-SEGMENTS\n")
	if sel < 0 || sel >= len(p.Audios) { // el audio marcado default o, si ninguno, el primero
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
			nombre = "Pista " + strconv.Itoa(sel+1)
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

// Media genera la playlist VOD de una rendition a partir de los inicios de sus segmentos (s)
// y la duración total. prefijo es el directorio relativo ("v", "a0"...) de init.mp4 y <n>.m4s.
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

// IniciosAudio devuelve los inicios 0, paso, 2·paso... (< total) de la rendition de audio.
func IniciosAudio(total, paso float64) []float64 {
	var r []float64
	for i := 0; paso > 0 && float64(i)*paso < total; i++ {
		r = append(r, float64(i)*paso)
	}
	return r
}
