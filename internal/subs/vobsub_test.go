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

// runRLE codifica una racha del RLE de 2 bits de DVD (long 0 = hasta el final de la línea).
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

// campoRLE codifica las líneas dadas (cada una, una lista de {long, color}) y alinea cada línea a byte.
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

// spuSintetico arma un SPU 6x4 en (10,20): líneas 0 y 2 (campo par) y 1 y 3 (campo impar).
func spuSintetico() []byte {
	par := campoRLE([][][2]int{{{2, 1}, {4, 2}}, {{1, 3}, {5, 0}}}) // y=0 y y=2
	impar := campoRLE([][][2]int{{{6, 1}}, {{0, 2}}})               // y=1 (6 px) y y=3 (hasta el final)
	cab := 4
	offPar, offImpar := cab, cab+len(par)
	ctl := cab + len(par) + len(impar)
	b := []byte{0, 0, byte(ctl >> 8), byte(ctl)}
	b = append(b, par...)
	b = append(b, impar...)
	// Secuencia 1: fecha 90 (=1,024 s), start, paleta, alfa, coordenadas, offsets, fin.
	sig2 := ctl + 4 + 1 + 3 + 3 + 7 + 5 + 1
	b = append(b, 0, 90, byte(sig2>>8), byte(sig2), 0x01, 0x03, 0x01, 0x23, 0x04, 0x0F, 0xF8,
		0x05, 0x00, 0xA0, 0x0F, 0x01, 0x40, 0x17, // x 10..15, y 20..23
		0x06, byte(offPar>>8), byte(offPar), byte(offImpar>>8), byte(offImpar), 0xFF)
	// Secuencia 2: fecha 180 (=2,048 s), stop; apunta a sí misma.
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
		t.Errorf("tiempos = %v %v", c.ini, c.fin)
	}
	// Valores de píxel 0..3 -> paleta 8,2,1,0... (b0=0x01 b1=0x23: c3=0, c2=1, c1=2, c0=3); alfa 0x0F,0xF8: a3=0,a2=15,a1=15,a0=8.
	px := func(x, y int) color.NRGBA { return c.img.NRGBAAt(x, y) }
	if px(0, 0) != (color.NRGBA{32, 0, 0, 255}) || px(2, 0) != (color.NRGBA{16, 0, 0, 255}) || px(5, 0) != (color.NRGBA{16, 0, 0, 255}) {
		t.Errorf("fila 0: %v %v %v", px(0, 0), px(2, 0), px(5, 0))
	}
	if px(0, 1) != (color.NRGBA{32, 0, 0, 255}) || px(5, 1) != (color.NRGBA{32, 0, 0, 255}) {
		t.Errorf("fila 1 (campo impar): %v %v", px(0, 1), px(5, 1))
	}
	if px(0, 2).A != 0 || px(1, 2) != (color.NRGBA{48, 0, 0, 136}) {
		t.Errorf("fila 2: %v %v", px(0, 2), px(1, 2))
	}
	if px(0, 3) != (color.NRGBA{16, 0, 0, 255}) || px(5, 3) != (color.NRGBA{16, 0, 0, 255}) {
		t.Errorf("fila 3 (relleno hasta el final): %v %v", px(0, 3), px(5, 3))
	}
}

func TestEnsamblarPartidoYCorrupto(t *testing.T) {
	spu := spuSintetico()
	e := &ensamblador{pal: paletaPrueba()}
	e.paquete(10, 0, []byte{0xFF}) // basura: tamaño enorme que nunca se completa
	e.paquete(10.5, 0, spu[:7])    // otro pts: descarta lo anterior; llega partido en dos
	e.paquete(10.5, 0, spu[7:])
	e.paquete(20, 0, spu[:len(spu)-9])                            // truncado: no se completa
	e.paquete(30, 0, []byte{0, 12, 0, 4, 1, 2, 3, 4, 5, 6, 7, 8}) // tamaño correcto pero control corrupto
	e.paquete(40, 1.5, spu)
	if len(e.cues) != 2 || e.cues[0].ini < 11.52 || e.cues[0].ini > 11.53 || e.cues[1].ini < 41.02 || e.cues[1].ini > 41.03 {
		t.Fatalf("cues = %d %+v", len(e.cues), e.cues)
	}
}

func TestDecodificarSPUTruncado(t *testing.T) {
	spu := spuSintetico()
	for n := 0; n < len(spu); n++ {
		_, _ = decodificarSPU(spu[:n], paletaPrueba()) // no debe entrar en pánico
	}
	// Datos RLE recortados pero con cabecera coherente.
	corto := append([]byte{}, spu...)
	corto[2], corto[3] = byte(len(spu)>>8), byte(len(spu))
	if _, err := decodificarSPU(corto[:len(corto)-3], paletaPrueba()); err == nil {
		t.Error("esperaba error con paquete truncado")
	}
}

// volcado imita la salida "-show_data" de ffprobe.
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
		t.Errorf("volcado = %q", g)
	}
	// Lectura en streaming del mismo documento.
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
	// Marcador anterior a la versión: sin campo Version.
	if err := os.WriteFile(dir+"/"+marcador, []byte(`{"Size":5,"Mtime":7,"Externos":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if Listo(dir, 5, 7, nil) {
		t.Error("una extracción sin versión no debería estar lista")
	}
}

// Generar un MKV con dvd_subtitle no es posible con ffmpeg (el codificador dvdsub solo acepta
// subtítulos de imagen y no hay origen sencillo): el extremo a extremo queda pendiente de una muestra real.
func TestExtraerVobSubExtremoAExtremo(t *testing.T) {
	t.Skip("sin muestra MKV con dvd_subtitle; probar a mano con un archivo real")
}
