package meta

import (
	"context"
	"fmt"
	"image"
	_ "image/jpeg" // registra el decodificador de póster.jpg
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"strconv"

	"github.com/PMolina00/maku/internal/store"
)

// ColorDominante calcula un acento "#rrggbb" a partir de una imagen JPEG: muestrea píxeles, descarta
// los casi negros, casi blancos y grises, toma el tono más poblado y normaliza saturación y luminosidad
// para que se lea sobre fondo oscuro. Devuelve ok=false si la imagen no tiene un color utilizable.
func ColorDominante(img image.Image) (string, bool) {
	const cubos = 12
	var n [cubos]int
	var sumaH, sumaS [cubos]float64
	b := img.Bounds()
	paso := max(1, min(b.Dx(), b.Dy())/80)
	muestras := 0
	for y := b.Min.Y; y < b.Max.Y; y += paso {
		for x := b.Min.X; x < b.Max.X; x += paso {
			muestras++
			r, g, bl, _ := img.At(x, y).RGBA()
			h, s, v := aHSV(float64(r)/65535, float64(g)/65535, float64(bl)/65535)
			if v < 0.2 || s < 0.25 || (v > 0.95 && s < 0.4) {
				continue
			}
			// Los cubos se centran en 0°, 30°, ...; el desvío h-centro evita el salto del rojo en 360°.
			c := int(math.Floor((h+15)/30)) % cubos
			d := h - float64(c)*30
			if d > 180 {
				d -= 360
			}
			n[c]++
			sumaH[c] += d
			sumaS[c] += s
		}
	}
	mejor := 0
	for c := range n {
		if n[c] > n[mejor] {
			mejor = c
		}
	}
	if muestras == 0 || n[mejor]*50 < muestras { // menos del 2 % de píxeles con color
		return "", false
	}
	h := math.Mod(float64(mejor)*30+sumaH[mejor]/float64(n[mejor])+360, 360)
	s := math.Min(0.85, math.Max(0.55, sumaS[mejor]/float64(n[mejor])))
	r, g, bl := deHSV(h, s, 0.9)
	return fmt.Sprintf("#%02x%02x%02x", r, g, bl), true
}

func aHSV(r, g, b float64) (h, s, v float64) {
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	v, d := mx, mx-mn
	if mx > 0 {
		s = d / mx
	}
	switch {
	case d == 0:
	case mx == r:
		h = 60 * math.Mod((g-b)/d, 6)
	case mx == g:
		h = 60 * ((b-r)/d + 2)
	default:
		h = 60 * ((r-g)/d + 4)
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

func deHSV(h, s, v float64) (uint8, uint8, uint8) {
	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60, 2)-1))
	m := v - c
	var r, g, b float64
	switch int(h / 60) {
	case 0:
		r, g, b = c, x, 0
	case 1:
		r, g, b = x, c, 0
	case 2:
		r, g, b = 0, c, x
	case 3:
		r, g, b = 0, x, c
	case 4:
		r, g, b = x, 0, c
	default:
		r, g, b = c, 0, x
	}
	return uint8(math.Round((r + m) * 255)), uint8(math.Round((g + m) * 255)), uint8(math.Round((b + m) * 255))
}

// colorDeArchivo calcula y guarda el color del póster local del título (ColorNinguno si no hay uno útil).
func colorDeArchivo(st *store.Store, dirImg string, titleID int64) error {
	color := store.ColorNinguno
	if f, err := os.Open(filepath.Join(dirImg, strconv.FormatInt(titleID, 10), "poster.jpg")); err == nil {
		img, _, derr := image.Decode(f)
		f.Close()
		if derr == nil {
			if c, ok := ColorDominante(img); ok {
				color = c
			}
		}
	}
	return st.GuardarColor(titleID, color)
}

// CalcularColores calcula el color de los títulos con póster en disco que aún no lo tienen. Lee solo
// archivos locales; no consulta TMDB.
func CalcularColores(ctx context.Context, st *store.Store, dirImg string, log *slog.Logger) {
	ids, err := st.TitulosSinColor()
	if err != nil {
		log.Error("metadatos: títulos sin color", "error", err)
		return
	}
	for _, id := range ids {
		if ctx.Err() != nil {
			return
		}
		if err := colorDeArchivo(st, dirImg, id); err != nil {
			log.Warn("metadatos: color del póster", "titulo", id, "error", err)
		}
	}
}
