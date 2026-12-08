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

// montarGestor escanea y prepara el archivo dado como "Peli (2020)" y devuelve el gestor, su id y su ruta.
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
		t.Fatalf("file no encontrado: %v", err)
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
		t.Fatalf("Abrir: %v, vía %v", err, s.Plan().Via)
	}
	if m := s.Master(1); strings.Count(m, "#EXT-X-MEDIA") != 1 || !strings.Contains(m, "a1.m3u8") {
		t.Fatalf("master inesperada:\n%s", m)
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
			t.Fatalf("segmento %s: %v", r, err)
		}
	}
	if _, err := s.Segmento(ctx, "v", 9999); !errors.Is(err, ErrFueraDeRango) {
		t.Fatalf("fuera de rango: %v", err)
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
		t.Fatalf("el directorio debía borrarse: %v", err)
	}
	if _, ok := g.Sesion(s.ID()); !ok {
		t.Fatal("la sesión inactiva debe conservarse")
	}
	if _, err := s.Segmento(ctx, "v", 0); err != nil {
		t.Fatalf("tras la limpieza el corredor debe recrearse: %v", err)
	}
	ahora = ahora.Add(7 * time.Hour)
	g.Limpiar()
	if _, ok := g.Sesion(s.ID()); ok {
		t.Fatal("la sesión caducada debe desaparecer")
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
		t.Fatal("la primera sesión debía eliminarse")
	}
	if _, ok := g.Sesion(b.ID()); !ok {
		t.Fatal("la segunda debe existir")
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
			t.Fatalf("%s: %v, vía %v (se esperaba %v)", caps, err, s.Plan().Via, via)
		}
		if _, ok := g.Sesion(s.ID()); ok || g.ej.ReproduccionesActivas() != 0 {
			t.Fatalf("%s: no debe registrarse ni lanzar ffmpeg", caps)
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
	for i := 0; i < 8; i++ { // s0 el más antiguo
		crear("s"+strconv.Itoa(i)+".mp4", 100, time.Duration(10-i)*time.Minute)
	}
	crear("s8.mp4", 100, 5*time.Second) // reciente: intocable
	// Segmentos: 900 B; tope 1000 → no se purga.
	if l, err := purgar(dir, 1000, ahora); err != nil || l != 0 {
		t.Fatalf("bajo el tope: %d %v", l, err)
	}
	// Tope 500 → objetivo 400: caen los 5 más antiguos (s0..s4) y quedan 400.
	l, err := purgar(dir, 500, ahora)
	if err != nil || l != 500 {
		t.Fatalf("liberado = %d (%v), esperado 500", l, err)
	}
	for _, n := range []string{"init.mp4", "notas.txt", "s5.mp4", "s8.mp4"} {
		if _, err := os.Stat(filepath.Join(dir, "sid", "v", n)); err != nil {
			t.Errorf("%s no debía borrarse", n)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "sid", "v", "s0.mp4")); err == nil {
		t.Error("s0.mp4 debía borrarse")
	}
}

func TestGestorResumenes(t *testing.T) {
	g, id, ruta, _ := montarGestor(t, testmedia.MKV, Opciones{})
	if len(g.Resumenes()) != 0 {
		t.Fatal("sin sesiones debería estar vacío")
	}
	s, err := g.Abrir(context.Background(), id, ruta, capsHLS)
	if err != nil {
		t.Fatal(err)
	}
	r := g.Resumenes()
	if len(r) != 1 || r[0].ID != s.ID() || r[0].Archivo != "Peli (2020).mkv" || r[0].Via == "" || r[0].Desde.IsZero() {
		t.Fatalf("resumen inesperado: %+v", r)
	}
}
