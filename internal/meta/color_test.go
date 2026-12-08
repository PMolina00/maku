package meta

import (
	"image"
	"image/color"
	"strconv"
	"testing"
)

func lisa(c color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 100, 150))
	for y := 0; y < 150; y++ {
		for x := 0; x < 100; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestColorDominanteRojoNormalizado(t *testing.T) {
	c, ok := ColorDominante(lisa(color.RGBA{R: 140, G: 10, B: 10, A: 255})) // rojo oscuro
	if !ok {
		t.Fatal("el rojo debía dar color")
	}
	r, _ := strconv.ParseUint(c[1:3], 16, 8)
	g, _ := strconv.ParseUint(c[3:5], 16, 8)
	b, _ := strconv.ParseUint(c[5:7], 16, 8)
	if r < 200 || g > 120 || b > 120 {
		t.Errorf("no es un rojo claro y legible: %s", c)
	}
}

func TestColorDominanteGrisSinColor(t *testing.T) {
	for _, c := range []color.Color{color.Gray{Y: 128}, color.Black, color.White} {
		if got, ok := ColorDominante(lisa(c)); ok {
			t.Errorf("%v dio color %s", c, got)
		}
	}
}
