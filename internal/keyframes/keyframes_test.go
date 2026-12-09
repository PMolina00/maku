package keyframes

import (
	"context"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/testmedia"
)

func TestIndexarCoincideConTiemposGOP(t *testing.T) {
	_, ffprobe := testmedia.Herramientas(t)
	kf, err := Indexar(context.Background(), ffprobe, testmedia.MKVGOP(t))
	if err != nil || len(kf) != len(testmedia.TiemposGOP) {
		t.Fatalf("Indexar = %v, %v", kf, err)
	}
	for i, k := range kf {
		if math.Abs(k-testmedia.TiemposGOP[i]) > 0.05 {
			t.Fatalf("keyframe %d = %v, want %v", i, k, testmedia.TiemposGOP[i])
		}
	}
}

func TestIndexarRapido(t *testing.T) {
	_, ffprobe := testmedia.Herramientas(t)
	kf, err := IndexarRapido(context.Background(), ffprobe, testmedia.MKVGOP(t), 11)
	if err != nil || len(kf) == 0 || math.Abs(kf[0]) > 0.05 {
		t.Fatalf("IndexarRapido = %v, %v", kf, err)
	}
	for i, k := range kf {
		if i > 0 && k <= kf[i-1] {
			t.Fatalf("not increasing: %v", kf)
		}
		if !slices.ContainsFunc(testmedia.TiemposGOP, func(g float64) bool { return math.Abs(g-k) <= 0.05 }) {
			t.Fatalf("%v is not a real keyframe (%v)", k, testmedia.TiemposGOP)
		}
	}
	mi, err := probe.Ejecutar(context.Background(), ffprobe, testmedia.MP4(t))
	if err != nil {
		t.Fatal(err)
	}
	if kf, err := IndexarRapido(context.Background(), ffprobe, testmedia.MP4(t), mi.Duracion); err != nil || len(kf) == 0 {
		t.Fatalf("MP4: %v, %v", kf, err)
	}
}

func TestValidarRapido(t *testing.T) {
	for nombre, kf := range map[string][]float64{"empty": nil, "does not cover": {0, 4}, "starts late": {20, 30, 40, 50}, "not increasing": {0, 5, 5}} {
		if err := validarRapido(kf, 600); !errors.Is(err, ErrIndiceRapido) {
			t.Errorf("%s: err = %v, want ErrIndiceRapido", nombre, err)
		}
	}
	if err := validarRapido([]float64{0, 4, 8, 12}, 20); err != nil {
		t.Errorf("valid list: %v", err)
	}
}

func TestTandas(t *testing.T) {
	ts := tandas(10000, 4, 1500)
	var todos []float64
	for _, x := range ts {
		if len(x) > 1500 {
			t.Fatalf("batch of %d", len(x))
		}
		todos = append(todos, x...)
	}
	if len(ts) != 2 || len(todos) != 2500 || todos[0] != 0 || todos[2499] != 9996 {
		t.Fatalf("%d batches, %d points", len(ts), len(todos))
	}
	if got := tandas(0, 4, 10); len(got) != 1 || len(got[0]) != 1 {
		t.Fatalf("duration 0: %v", got)
	}
}

func TestSegmentar(t *testing.T) {
	kf := []float64{0, 2.4, 3.6, 7.2, 9.0}
	casos := []struct {
		nombre string
		kf     []float64
		umbral float64
		quiero []float64
	}{
		{"threshold 4", kf, 4, []float64{0, 7.2}},
		{"threshold 1: one per GOP", kf, 1, kf},
		{"one keyframe", []float64{0}, 4, []float64{0}},
		{"empty", nil, 4, nil},
	}
	for _, c := range casos {
		if got := Segmentar(c.kf, 11, c.umbral); !slices.Equal(got, c.quiero) {
			t.Errorf("%s: %v, want %v", c.nombre, got, c.quiero)
		}
	}
}

func TestCodificarDecodificar(t *testing.T) {
	kf := []float64{0, 2.4, 9.0}
	got, err := Decodificar(Codificar(kf))
	if err != nil || !slices.Equal(got, kf) {
		t.Fatalf("round trip = %v, %v", got, err)
	}
	if _, err := Decodificar([]byte{1, 2, 3}); err == nil {
		t.Fatal("expected an error with an invalid length")
	}
}
