package session

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/playplan"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/testmedia"
)

var capsHLS = playplan.Caps{Video: map[string]bool{"h264": true}, Audio: map[string]bool{"aac": true, "flac": true}}

// montarGestor scans and prepares the given file as "Peli (2020)" and returns the gestor, its id and its path.
func montarGestor(t *testing.T, gen func(testing.TB) string, op Opciones) (*Gestor, int64, string, string) {
	t.Helper()
	ffmpeg, ffprobe := testmedia.Herramientas(t)
	datos, err := os.ReadFile(gen(t))
	if err != nil {
		t.Fatal(err)
	}
	raiz := testmedia.DirTemp(t)
	ruta := filepath.Join(raiz, "Peli (2020)", "Peli (2020).mkv")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ruta, datos, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "g.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	if _, err := scan.Escanear(context.Background(), st, []string{raiz}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := scan.Preparar(context.Background(), st, ffprobe); err != nil {
		t.Fatal(err)
	}
	f, ok, err := st.FilePorPath(ruta)
	if err != nil || !ok {
		t.Fatalf("file not found: %v", err)
	}
	g, err := NuevoGestor(st, ffrun.New(ffrun.DefaultConfig()), ffmpeg, ffprobe, filepath.Join(testmedia.DirTemp(t), "seg"), op)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Cerrar)
	return g, f.ID, ruta, g.base
}

func TestGestorHLS(t *testing.T) {
	g, id, ruta, _ := montarGestor(t, testmedia.MKV, Opciones{})
	ctx := context.Background()
	s, err := g.Abrir(ctx, id, ruta, capsHLS)
	if err != nil || s.Plan().Via != playplan.HLS {
		t.Fatalf("Abrir: %v, route %v", err, s.Plan().Via)
	}
	if m := s.Master(1); strings.Count(m, "#EXT-X-MEDIA") != 1 || !strings.Contains(m, "a1.m3u8") {
		t.Fatalf("unexpected master:\n%s", m)
	}
	for _, r := range []string{"v", "a1"} {
		if p, err := s.Playlist(r); err != nil || !strings.HasPrefix(p, "#EXTM3U") || !strings.Contains(p, "#EXT-X-ENDLIST") {
			t.Fatalf("playlist %s: %v\n%s", r, err, p)
		}
	}
	if b, err := s.Init(ctx, "v"); err != nil || !bytes.Contains(b[:min(len(b), 12)], []byte("ftyp")) {
		t.Fatalf("init: %v", err)
	}
	for _, r := range []string{"v", "a1"} {
		if b, err := s.Segmento(ctx, r, 0); err != nil || !bytes.Contains(b[:min(len(b), 12)], []byte("moof")) {
			t.Fatalf("segment %s: %v", r, err)
		}
	}
	if _, err := s.Segmento(ctx, "v", 9999); !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("out of range: %v", err)
	}
	if _, err := s.Playlist("a9"); !errors.Is(err, ErrRendition) {
		t.Fatalf("rend inexistente: %v", err)
	}
	if _, err := s.Segmento(ctx, "x", 0); !errors.Is(err, ErrRendition) {
		t.Fatalf("rend inexistente: %v", err)
	}
}

func TestGestorLimpieza(t *testing.T) {
	ahora := time.Now()
	g, id, ruta, base := montarGestor(t, testmedia.MKV, Opciones{Ahora: func() time.Time { return ahora }})
	ctx := context.Background()
	s, err := g.Abrir(ctx, id, ruta, capsHLS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Segmento(ctx, "v", 0); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(base, s.ID(), "v")
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	ahora = ahora.Add(2 * time.Minute)
	g.Limpiar()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("the directory should have been removed: %v", err)
	}
	if _, ok := g.Sesion(s.ID()); !ok {
		t.Fatal("the idle session must be kept")
	}
	if _, err := s.Segmento(ctx, "v", 0); err != nil {
		t.Fatalf("after cleanup the corredor must be recreated: %v", err)
	}
	ahora = ahora.Add(7 * time.Hour)
	g.Limpiar()
	if _, ok := g.Sesion(s.ID()); ok {
		t.Fatal("the expired session must disappear")
	}
}

func TestGestorMaximo(t *testing.T) {
	g, id, ruta, _ := montarGestor(t, testmedia.MKV, Opciones{Maximo: 1})
	a, err := g.Abrir(context.Background(), id, ruta, capsHLS)
	if err != nil {
		t.Fatal(err)
	}
	b, err := g.Abrir(context.Background(), id, ruta, capsHLS)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := g.Sesion(a.ID()); ok {
		t.Fatal("the first session should have been removed")
	}
	if _, ok := g.Sesion(b.ID()); !ok {
		t.Fatal("the second must exist")
	}
}

func TestGestorDirectoYExterno(t *testing.T) {
	g, id, ruta, _ := montarGestor(t, testmedia.MP4, Opciones{})
	completas := playplan.Caps{Video: map[string]bool{"h264": true}, Audio: map[string]bool{"aac": true}}
	for caps, via := range map[string]playplan.Via{"completas": playplan.Directo, "sin h264": playplan.Externo} {
		c := completas
		if caps == "sin h264" {
			c = playplan.Caps{Video: map[string]bool{}, Audio: completas.Audio}
		}
		s, err := g.Abrir(context.Background(), id, ruta, c)
		if err != nil || s.Plan().Via != via {
			t.Fatalf("%s: %v, route %v (expected %v)", caps, err, s.Plan().Via, via)
		}
		if _, ok := g.Sesion(s.ID()); ok || g.ej.ReproduccionesActivas() != 0 {
			t.Fatalf("%s: must not be registered nor start ffmpeg", caps)
		}
	}
}

func TestPurgar(t *testing.T) {
	dir := t.TempDir()
	ahora := time.Now()
	crear := func(nombre string, tam int, edad time.Duration) {
		p := filepath.Join(dir, "sid", "v", nombre)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, make([]byte, tam), 0o644); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(p, ahora.Add(-edad), ahora.Add(-edad))
	}
	crear("init.mp4", 100, time.Hour)
	crear("notas.txt", 100, time.Hour)
	for i := 0; i < 8; i++ { // s0 is the oldest
		crear("s"+strconv.Itoa(i)+".mp4", 100, time.Duration(10-i)*time.Minute)
	}
	crear("s8.mp4", 100, 5*time.Second) // recent: untouchable
	// Segments: 900 B; limit 1000 → no purge.
	if l, err := purgar(dir, 1000, ahora); err != nil || l != 0 {
		t.Fatalf("below the limit: %d %v", l, err)
	}
	// Limit 500 → target 400: the 5 oldest (s0..s4) go and 400 remain.
	l, err := purgar(dir, 500, ahora)
	if err != nil || l != 500 {
		t.Fatalf("freed = %d (%v), expected 500", l, err)
	}
	for _, n := range []string{"init.mp4", "notas.txt", "s5.mp4", "s8.mp4"} {
		if _, err := os.Stat(filepath.Join(dir, "sid", "v", n)); err != nil {
			t.Errorf("%s should not have been deleted", n)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "sid", "v", "s0.mp4")); err == nil {
		t.Error("s0.mp4 should have been deleted")
	}
}

func TestGestorResumenes(t *testing.T) {
	g, id, ruta, _ := montarGestor(t, testmedia.MKV, Opciones{})
	if len(g.Resumenes()) != 0 {
		t.Fatal("with no sessions it should be empty")
	}
	s, err := g.Abrir(context.Background(), id, ruta, capsHLS)
	if err != nil {
		t.Fatal(err)
	}
	r := g.Resumenes()
	if len(r) != 1 || r[0].ID != s.ID() || r[0].Archivo != "Peli (2020).mkv" || r[0].Via == "" || r[0].Desde.IsZero() {
		t.Fatalf("unexpected summary: %+v", r)
	}
}
