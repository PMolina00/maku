package subs

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"
)

// runRLE encodes a run of the DVD 2-bit RLE (long 0 = until the end of the line).
func runRLE(nib *[]int, long, c int) {
	switch {
	case long == 0:
		*nib = append(*nib, 0, 0, 0, c)
	case long <= 3:
		*nib = append(*nib, long<<2|c)
	case long <= 15:
		*nib = append(*nib, long>>2, (long<<2|c)&15)
	case long <= 63:
		v := long<<2 | c
		*nib = append(*nib, 0, v>>4, v&15)
	default:
		v := long<<2 | c
		*nib = append(*nib, v>>8, v>>4&15, v&15)
	}
}

// campoRLE encodes the given lines (each one a list of {long, color}) and byte-aligns each line.
func campoRLE(lineas [][][2]int) []byte {
	var out []byte
	for _, l := range lineas {
		var n []int
		for _, r := range l {
			runRLE(&n, r[0], r[1])
		}
		if len(n)%2 == 1 {
			n = append(n, 0)
		}
		for i := 0; i < len(n); i += 2 {
			out = append(out, byte(n[i]<<4|n[i+1]))
		}
	}
	return out
}

// spuSintetico builds a 6x4 SPU at (10,20): lines 0 and 2 (even field) and 1 and 3 (odd field).
func spuSintetico() []byte {
	par := campoRLE([][][2]int{{{2, 1}, {4, 2}}, {{1, 3}, {5, 0}}}) // y=0 and y=2
	impar := campoRLE([][][2]int{{{6, 1}}, {{0, 2}}})               // y=1 (6 px) and y=3 (to the end)
	cab := 4
	offPar, offImpar := cab, cab+len(par)
	ctl := cab + len(par) + len(impar)
	b := []byte{0, 0, byte(ctl >> 8), byte(ctl)}
	b = append(b, par...)
	b = append(b, impar...)
	// Sequence 1: date 90 (=1.024 s), start, palette, alpha, coordinates, offsets, end.
	sig2 := ctl + 4 + 1 + 3 + 3 + 7 + 5 + 1
	b = append(b, 0, 90, byte(sig2>>8), byte(sig2), 0x01, 0x03, 0x01, 0x23, 0x04, 0x0F, 0xF8,
		0x05, 0x00, 0xA0, 0x0F, 0x01, 0x40, 0x17, // x 10..15, y 20..23
		0x06, byte(offPar>>8), byte(offPar), byte(offImpar>>8), byte(offImpar), 0xFF)
	// Sequence 2: date 180 (=2.048 s), stop; points to itself.
	b = append(b, 0, 180, byte(sig2>>8), byte(sig2), 0x02, 0xFF)
	b[0], b[1] = byte(len(b)>>8), byte(len(b))
	return b
}

func paletaPrueba() (p [16]color.NRGBA) {
	for i := range p {
		p[i] = color.NRGBA{uint8(i * 16), 0, 0, 255}
	}
	return
}

func TestDecodificarSPU(t *testing.T) {
	c, err := decodificarSPU(spuSintetico(), paletaPrueba())
	if err != nil {
		t.Fatal(err)
	}
	if c.x != 10 || c.y != 20 || c.w != 6 || c.h != 4 {
		t.Fatalf("rect = %d,%d %dx%d", c.x, c.y, c.w, c.h)
	}
	if c.ini < 1.023 || c.ini > 1.025 || c.fin < 2.047 || c.fin > 2.049 {
		t.Errorf("times = %v %v", c.ini, c.fin)
	}
	// Pixel values 0..3 -> palette 8,2,1,0... (b0=0x01 b1=0x23: c3=0, c2=1, c1=2, c0=3); alpha 0x0F,0xF8: a3=0,a2=15,a1=15,a0=8.
	px := func(x, y int) color.NRGBA { return c.img.NRGBAAt(x, y) }
	if px(0, 0) != (color.NRGBA{32, 0, 0, 255}) || px(2, 0) != (color.NRGBA{16, 0, 0, 255}) || px(5, 0) != (color.NRGBA{16, 0, 0, 255}) {
		t.Errorf("row 0: %v %v %v", px(0, 0), px(2, 0), px(5, 0))
	}
	if px(0, 1) != (color.NRGBA{32, 0, 0, 255}) || px(5, 1) != (color.NRGBA{32, 0, 0, 255}) {
		t.Errorf("row 1 (odd field): %v %v", px(0, 1), px(5, 1))
	}
	if px(0, 2).A != 0 || px(1, 2) != (color.NRGBA{48, 0, 0, 136}) {
		t.Errorf("row 2: %v %v", px(0, 2), px(1, 2))
	}
	if px(0, 3) != (color.NRGBA{16, 0, 0, 255}) || px(5, 3) != (color.NRGBA{16, 0, 0, 255}) {
		t.Errorf("row 3 (fill to the end): %v %v", px(0, 3), px(5, 3))
	}
}

func TestEnsamblarPartidoYCorrupto(t *testing.T) {
	spu := spuSintetico()
	e := &ensamblador{pal: paletaPrueba()}
	e.paquete(10, 0, []byte{0xFF}) // garbage: huge size that never completes
	e.paquete(10.5, 0, spu[:7])    // another pts: discards the previous one; arrives split in two
	e.paquete(10.5, 0, spu[7:])
	e.paquete(20, 0, spu[:len(spu)-9])                            // truncated: never completes
	e.paquete(30, 0, []byte{0, 12, 0, 4, 1, 2, 3, 4, 5, 6, 7, 8}) // correct size but corrupt control
	e.paquete(40, 1.5, spu)
	if len(e.cues) != 2 || e.cues[0].ini < 11.52 || e.cues[0].ini > 11.53 || e.cues[1].ini < 41.02 || e.cues[1].ini > 41.03 {
		t.Fatalf("cues = %d %+v", len(e.cues), e.cues)
	}
}

func TestDecodificarSPUTruncado(t *testing.T) {
	spu := spuSintetico()
	for n := 0; n < len(spu); n++ {
		_, _ = decodificarSPU(spu[:n], paletaPrueba()) // must not panic
	}
	// Truncated RLE data but with a consistent header.
	corto := append([]byte{}, spu...)
	corto[2], corto[3] = byte(len(spu)>>8), byte(len(spu))
	if _, err := decodificarSPU(corto[:len(corto)-3], paletaPrueba()); err == nil {
		t.Error("expected an error with a truncated packet")
	}
}

// volcado imitates the "-show_data" output of ffprobe.
func volcado(b []byte) string {
	var sb strings.Builder
	sb.WriteString("\n")
	for i := 0; i < len(b); i += 16 {
		fin := min(i+16, len(b))
		fmt.Fprintf(&sb, "%08x: ", i)
		for j := i; j < i+16; j += 2 {
			switch {
			case j+1 < fin:
				fmt.Fprintf(&sb, "%02x%02x ", b[j], b[j+1])
			case j < fin:
				fmt.Fprintf(&sb, "%02x   ", b[j])
			default:
				sb.WriteString("     ")
			}
		}
		sb.WriteString(" " + strings.Repeat("a", fin-i) + "\n")
	}
	return sb.String()
}

func TestParsearVolcadoYExtradata(t *testing.T) {
	raw, err := os.ReadFile("testdata/paquetes.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct{ Packets []paqueteProbe }
	if err := json.Unmarshal(raw, &m); err != nil || len(m.Packets) != 1 {
		t.Fatal(err)
	}
	if g := string(hexDeVolcado(m.Packets[0].Data)); g != "Hola mundo largo para pasar de 16 bytes ok" {
		t.Errorf("dump = %q", g)
	}
	// Streaming read of the same document.
	e := &ensamblador{}
	if err := leerPaquetes(json.NewDecoder(bytes.NewReader(raw)), e); err != nil {
		t.Fatal(err)
	}
	idx := "# VobSub index file\nsize: 720x576\npalette: 000000, ffffff, 102030, 405060, 000000, 000000, 000000, 000000, 000000, 000000, 000000, 000000, 000000, 000000, 000000, 0a0b0c\n"
	w, h, pal := parsearIdx(string(hexDeVolcado(volcado([]byte(idx)))))
	if w != 720 || h != 576 || pal[1] != (color.NRGBA{255, 255, 255, 255}) || pal[2] != (color.NRGBA{0x10, 0x20, 0x30, 255}) || pal[15] != (color.NRGBA{10, 11, 12, 255}) {
		t.Errorf("idx = %d %d %v", w, h, pal)
	}
}

func TestConstruirJSONVob(t *testing.T) {
	c, _ := decodificarSPU(spuSintetico(), paletaPrueba())
	d := c
	d.ini, d.fin = 3, 0
	b, err := construirJSONVob(720, 480, []cueVob{c, d})
	if err != nil {
		t.Fatal(err)
	}
	var a artefactoVob
	if err := json.Unmarshal(b, &a); err != nil || a.Ancho != 720 || a.Alto != 480 || len(a.Cues) != 2 || a.Cues[1].Fin != 8 {
		t.Fatalf("json = %v %+v", err, a)
	}
	raw, _ := base64.StdEncoding.DecodeString(a.Cues[0].PNG)
	if im, err := png.Decode(bytes.NewReader(raw)); err != nil || im.Bounds().Dx() != 6 || im.Bounds().Dy() != 4 {
		t.Errorf("png: %v", err)
	}
}

func TestListoExtraccionAntigua(t *testing.T) {
	dir := t.TempDir()
	// Marker predating the version: no Version field.
	if err := os.WriteFile(dir+"/"+marcador, []byte(`{"Size":5,"Mtime":7,"Externos":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if Listo(dir, 5, 7, nil) {
		t.Error("an extraction without a version should not be ready")
	}
}

// Generating an MKV with dvd_subtitle is not possible with ffmpeg (the dvdsub encoder only accepts
// image subtitles and there is no simple source): the end-to-end test is pending a real sample.
func TestExtraerVobSubExtremoAExtremo(t *testing.T) {
	t.Skip("no MKV sample with dvd_subtitle; test by hand with a real file")
}
