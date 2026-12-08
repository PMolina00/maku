package testmedia

import (
	"math"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// Los keyframes reales de la muestra de GOP irregular coinciden con los forzados (±1 fotograma).
func TestMKVGOPKeyframes(t *testing.T) {
	_, ffprobe := Herramientas(t)
	ruta := MKVGOP(t)
	salida, err := exec.Command(ffprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags", "-of", "csv", ruta).Output()
	if err != nil {
		t.Fatal(err)
	}
	var reales []float64
	for _, l := range strings.Split(strings.TrimSpace(string(salida)), "\n") {
		c := strings.Split(strings.TrimSpace(l), ",") // packet,pts_time,flags
		if len(c) >= 3 && strings.HasPrefix(c[2], "K") {
			s, err := strconv.ParseFloat(c[1], 64)
			if err != nil {
				t.Fatal(err)
			}
			reales = append(reales, s)
		}
	}
	if len(reales) != len(TiemposGOP) {
		t.Fatalf("keyframes = %v, quiero %v", reales, TiemposGOP)
	}
	for i, want := range TiemposGOP {
		if math.Abs(reales[i]-want) > 0.04 {
			t.Errorf("keyframe %d en %.3f s, quiero %.3f s", i, reales[i], want)
		}
	}
}
