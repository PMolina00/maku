package subs

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// maxJSONVob bounds the size of the {idx}.vob.json artifact sent to the browser.
const maxJSONVob = 30 << 20

var errSPU = errors.New("corrupt DVD subpicture")

// cueVob is an already decoded subpicture; ini and fin in seconds (fin 0 = unknown).
type cueVob struct {
	ini, fin   float64
	x, y, w, h int
	img        *image.NRGBA
}

func be16(b []byte) int { return int(b[0])<<8 | int(b[1]) }

// decodificarSPU decodes a complete DVD subpicture (header, RLE image and control sequences).
// Times are relative to the packet (the start/stop command of the control sequence).
func decodificarSPU(b []byte, pal [16]color.NRGBA) (cueVob, error) {
	if len(b) < 4 {
		return cueVob{}, errSPU
	}
	if tam := be16(b); tam < 4 || tam > len(b) {
		return cueVob{}, errSPU
	} else {
		b = b[:tam]
	}
	var (
		c                  cueVob
		cidx, alfa         [4]int
		off                [2]int
		hayStart, hayCoord bool
		x1, x2, y1, y2     int
		ctl                = be16(b[2:])
		hayOff             bool
	)
	for vueltas := 0; vueltas < 64; vueltas++ {
		if ctl < 4 || ctl+4 > len(b) {
			return cueVob{}, errSPU
		}
		fecha := float64(be16(b[ctl:])) * 1024 / 90000
		sig := be16(b[ctl+2:])
		p := ctl + 4
	cmds:
		for p < len(b) {
			n := 1 // command bytes including the code
			switch b[p] {
			case 0x00: // forced
			case 0x01:
				hayStart, c.ini = true, fecha
			case 0x02:
				c.fin = fecha
			case 0x03, 0x04:
				n = 3
				if p+n > len(b) {
					return cueVob{}, errSPU
				}
				v := [4]int{int(b[p+2] & 15), int(b[p+2] >> 4), int(b[p+1] & 15), int(b[p+1] >> 4)}
				if b[p] == 3 {
					cidx = v
				} else {
					alfa = v
				}
			case 0x05:
				n = 7
				if p+n > len(b) {
					return cueVob{}, errSPU
				}
				d := b[p+1 : p+7]
				x1, x2 = int(d[0])<<4|int(d[1])>>4, int(d[1]&15)<<8|int(d[2])
				y1, y2 = int(d[3])<<4|int(d[4])>>4, int(d[4]&15)<<8|int(d[5])
				hayCoord = true
			case 0x06:
				n = 5
				if p+n > len(b) {
					return cueVob{}, errSPU
				}
				off[0], off[1], hayOff = be16(b[p+1:]), be16(b[p+3:]), true
			case 0xFF:
				break cmds
			default:
				return cueVob{}, errSPU
			}
			p += n
		}
		if sig <= ctl {
			break
		}
		ctl = sig
	}
	c.x, c.y, c.w, c.h = x1, y1, x2-x1+1, y2-y1+1
	if !hayStart || !hayCoord || !hayOff || c.w < 1 || c.h < 1 || c.w > 4096 || c.h > 4096 {
		return cueVob{}, errSPU
	}
	c.img = image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	var col [4]color.NRGBA
	for i := range col {
		col[i] = pal[cidx[i]]
		col[i].A = uint8(alfa[i] * 17)
	}
	for campo := 0; campo < 2; campo++ {
		if err := decodificarCampo(b, off[campo], campo, c.img, col); err != nil {
			return cueVob{}, err
		}
	}
	return c, nil
}

// decodificarCampo decodes the even (field 0) or odd (field 1) lines of the 2-bit RLE.
func decodificarCampo(b []byte, pos, campo int, img *image.NRGBA, col [4]color.NRGBA) error {
	if pos < 4 || pos >= len(b) {
		return errSPU
	}
	nib := pos * 2
	leer := func() (int, error) {
		if nib/2 >= len(b) {
			return 0, errSPU
		}
		v := int(b[nib/2]>>(4*uint(1-nib%2))) & 15
		nib++
		return v, nil
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := campo; y < h; y += 2 {
		for x := 0; x < w; {
			v, err := leer()
			if err != nil {
				return err
			}
			for _, umbral := range []int{4, 0x10, 0x40} {
				if v >= umbral {
					break
				}
				n, err := leer()
				if err != nil {
					return err
				}
				v = v<<4 | n
			}
			run, c := v>>2, v&3
			if run == 0 || run > w-x {
				run = w - x // 0 = until the end of the line
			}
			if col[c].A != 0 {
				for i := 0; i < run; i++ {
					img.SetNRGBA(x+i, y, col[c])
				}
			}
			x += run
		}
		nib += nib % 2 // each line ends byte-aligned
	}
	return nil
}

// hexDeVolcado extracts the bytes from the hex dump of ffprobe ("00000000: 486f 6c61  Hola").
func hexDeVolcado(s string) []byte {
	var out []byte
	for _, l := range strings.Split(s, "\n") {
		i := strings.Index(l, ": ")
		if i < 0 {
			continue
		}
		for _, g := range strings.Split(l[i+2:], " ") {
			b, err := hex.DecodeString(g)
			if g == "" || err != nil {
				break // two spaces: the ASCII column starts
			}
			out = append(out, b...)
		}
	}
	return out
}

// parsearIdx reads size and palette from the extradata (.idx-style text). Without a palette it uses a grayscale.
func parsearIdx(txt string) (w, h int, pal [16]color.NRGBA) {
	for i := range pal {
		g := uint8(i * 17)
		pal[i] = color.NRGBA{g, g, g, 255}
	}
	for _, l := range strings.Split(txt, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		v = strings.TrimSpace(v)
		switch {
		case ok && strings.EqualFold(k, "size"):
			a, b, _ := strings.Cut(v, "x")
			w, _ = strconv.Atoi(a)
			h, _ = strconv.Atoi(b)
		case ok && strings.EqualFold(k, "palette"):
			for i, c := range strings.Split(v, ",") {
				if n, err := strconv.ParseUint(strings.TrimSpace(c), 16, 32); err == nil && i < 16 {
					pal[i] = color.NRGBA{uint8(n >> 16), uint8(n >> 8), uint8(n), 255}
				}
			}
		}
	}
	return
}

// ensamblador gathers the container packets into complete subpictures (the header size rules).
type ensamblador struct {
	buf   []byte
	pts   float64
	dur   float64
	pal   [16]color.NRGBA
	cues  []cueVob
	json  int // accumulated approximate size
	lleno bool
}

func (e *ensamblador) paquete(pts, dur float64, d []byte) {
	if e.lleno || len(d) == 0 {
		return
	}
	if len(e.buf) > 0 && pts != e.pts {
		e.buf = nil // the previous one was incomplete: discard it
	}
	if len(e.buf) == 0 {
		e.pts, e.dur = pts, dur
	}
	e.buf = append(e.buf, d...)
	if len(e.buf) < 2 {
		return
	}
	tam := be16(e.buf)
	if tam < 4 {
		e.buf = nil
		return
	}
	if len(e.buf) < tam {
		return
	}
	c, err := decodificarSPU(e.buf[:tam], e.pal)
	e.buf = nil
	if err != nil {
		return // corrupt packet: skip it
	}
	c.ini += e.pts
	if c.fin > 0 {
		c.fin += e.pts
	} else if e.dur > 0 {
		c.fin = c.ini + e.dur
	}
	// The base64 PNG size is estimated to bound the JSON.
	e.json += c.w*c.h/2 + 200
	if e.json > maxJSONVob {
		slog.Warn("VobSub subtitles truncated by size", "cues", len(e.cues))
		e.lleno = true
		return
	}
	e.cues = append(e.cues, c)
}

type cueJSON struct {
	Ini float64 `json:"ini"`
	Fin float64 `json:"fin"`
	X   int     `json:"x"`
	Y   int     `json:"y"`
	W   int     `json:"w"`
	H   int     `json:"h"`
	PNG string  `json:"png"`
}

type artefactoVob struct {
	Ancho int       `json:"ancho"`
	Alto  int       `json:"alto"`
	Cues  []cueJSON `json:"cues"`
}

// construirJSONVob fills in the missing ends (up to the next cue) and serializes with base64 PNGs.
func construirJSONVob(ancho, alto int, cues []cueVob) ([]byte, error) {
	a := artefactoVob{ancho, alto, []cueJSON{}}
	for i, c := range cues {
		if c.fin <= c.ini {
			c.fin = c.ini + 5
			if i+1 < len(cues) && cues[i+1].ini < c.fin {
				c.fin = cues[i+1].ini
			}
		}
		var b bytes.Buffer
		if err := png.Encode(&b, c.img); err != nil {
			return nil, err
		}
		a.Cues = append(a.Cues, cueJSON{c.ini, c.fin, c.x, c.y, c.w, c.h, base64.StdEncoding.EncodeToString(b.Bytes())})
	}
	return json.Marshal(a)
}

// buscarFFprobe derives ffprobe from the ffmpeg path (a sibling in the same directory).
func buscarFFprobe(ffmpeg string) string {
	dir := filepath.Dir(ffmpeg)
	for _, n := range []string{"ffprobe", "ffmpeg.ffprobe"} { // the second one is the snap one
		for _, ext := range []string{"", ".exe"} {
			p := filepath.Join(dir, n+ext)
			if fi, err := os.Stat(p); err == nil && !fi.IsDir() && dir != "." {
				return p
			}
		}
	}
	return "ffprobe"
}

type paqueteProbe struct {
	PtsTime      string `json:"pts_time"`
	DurationTime string `json:"duration_time"`
	Data         string `json:"data"`
}

// extraerVobSub dumps the dvd_subtitle track idx of entrada to {dir}/{idx}.vob.json using only ffprobe.
func extraerVobSub(ctx context.Context, ffprobe, entrada string, idx int64, dir string) error {
	i := strconv.FormatInt(idx, 10)
	out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", i, "-show_streams", "-show_data", "-of", "json", entrada).Output()
	if err != nil {
		return fmt.Errorf("ffprobe (streams): %w", err)
	}
	var si struct {
		Streams []struct {
			Width, Height int
			Extradata     string
		}
	}
	if err := json.Unmarshal(out, &si); err != nil || len(si.Streams) == 0 {
		return fmt.Errorf("ffprobe (streams): invalid output")
	}
	w, h, pal := parsearIdx(string(hexDeVolcado(si.Streams[0].Extradata)))
	if w <= 0 || h <= 0 {
		w, h = si.Streams[0].Width, si.Streams[0].Height
	}
	if w <= 0 || h <= 0 {
		w, h = 720, 480
	}

	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", i, "-show_packets", "-show_data", "-of", "json", entrada)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("ffprobe (packets): %w", err)
	}
	e := &ensamblador{pal: pal}
	if err := leerPaquetes(json.NewDecoder(pipe), e); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return err
	}
	if err := cmd.Wait(); err != nil {
		return fmt.Errorf("ffprobe (packets): %w", err)
	}
	b, err := construirJSONVob(w, h, e.cues)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, i+".vob.json"), b, 0o644)
}

// leerPaquetes streams through the "packets" array of the ffprobe JSON output.
func leerPaquetes(dec *json.Decoder, e *ensamblador) error {
	for { // advance to the "packets" key
		t, err := dec.Token()
		if err != nil {
			return fmt.Errorf("ffprobe (packets): %w", err)
		}
		if k, ok := t.(string); ok && k == "packets" {
			break
		}
	}
	if t, err := dec.Token(); err != nil || t != json.Delim('[') {
		return fmt.Errorf("ffprobe (packets): invalid output")
	}
	for dec.More() {
		var p paqueteProbe
		if err := dec.Decode(&p); err != nil {
			return fmt.Errorf("ffprobe (packets): %w", err)
		}
		pts, err := strconv.ParseFloat(p.PtsTime, 64)
		if err != nil {
			continue
		}
		dur, _ := strconv.ParseFloat(p.DurationTime, 64)
		e.paquete(pts, dur, hexDeVolcado(p.Data))
	}
	return nil
}
