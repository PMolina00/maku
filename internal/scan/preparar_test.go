package scan

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/keyframes"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/testmedia"
)

// montarMedia crea una raíz con el MKV de testmedia como "Peli (2020)" y la escanea.
func montarMedia(t *testing.T) (*store.Store, string, string) {
	t.Helper()
	_, ffprobe := testmedia.Herramientas(t)
	datos, err := os.ReadFile(testmedia.MKV(t))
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
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	escanear(t, st, raiz)
	return st, raiz, ffprobe
}

func TestPrepararGuardaStreams(t *testing.T) {
	st, raiz, ffprobe := montarMedia(t)
	n, e, err := Preparar(context.Background(), st, ffprobe)
	if err != nil || n != 1 || e != 0 {
		t.Fatalf("Preparar = %d, %d, %v", n, e, err)
	}
	f, _, _ := st.FilePorPath(filepath.Join(raiz, "Peli (2020)", "Peli (2020).mkv"))
	if f.Duration <= 0 || f.Container == "" {
		t.Fatalf("file sin datos: %+v", f)
	}
	if pend, _ := st.FilesSinPreparar(); len(pend) != 0 {
		t.Fatalf("prepared_at sin fijar: %v", pend)
	}
	ss, err := st.StreamsDeFile(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	var tipos []string
	for _, s := range ss {
		tipos = append(tipos, s.Type)
	}
	if len(ss) != 6 || ss[0].Type != "v" || ss[0].Codec != "h264" ||
		ss[1].Type != "a" || ss[1].Codec != "aac" || ss[1].Channels != 2 || ss[1].Lang != "jpn" ||
		ss[2].Codec != "ac3" || ss[2].Channels != 6 || ss[2].Lang != "eng" ||
		ss[3].Type != "s" || ss[4].Type != "s" || ss[5].Type != "att" || ss[5].Title == "" {
		t.Fatalf("streams inesperados: %v %+v", tipos, ss)
	}
}

func TestPrepararIdempotente(t *testing.T) {
	st, _, ffprobe := montarMedia(t)
	Preparar(context.Background(), st, ffprobe)
	n, e, err := Preparar(context.Background(), st, ffprobe)
	if err != nil || n != 0 || e != 0 {
		t.Fatalf("segunda llamada = %d, %d, %v", n, e, err)
	}
}

func TestPrepararArchivoInvalidoNoAborta(t *testing.T) {
	st, raiz, ffprobe := montarMedia(t)
	crear(t, raiz, "Basura (2018)/Basura (2018).mkv") // contiene solo "x"
	escanear(t, st, raiz)
	n, e, err := Preparar(context.Background(), st, ffprobe)
	if err != nil || n != 1 || e != 1 {
		t.Fatalf("Preparar = %d, %d, %v; se esperaba 1 preparado y 1 error", n, e, err)
	}
}

func TestPrepararGuardaKeyframes(t *testing.T) {
	_, ffprobe := testmedia.Herramientas(t)
	datos, err := os.ReadFile(testmedia.MKVGOP(t))
	if err != nil {
		t.Fatal(err)
	}
	raiz := testmedia.DirTemp(t)
	ruta := filepath.Join(raiz, "Peli (2020)", "Peli (2020).mkv")
	os.MkdirAll(filepath.Dir(ruta), 0o755)
	if err := os.WriteFile(ruta, datos, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	escanear(t, st, raiz)
	if n, e, err := Preparar(context.Background(), st, ffprobe); err != nil || n != 1 || e != 0 {
		t.Fatalf("Preparar = %d, %d, %v", n, e, err)
	}
	f, _, _ := st.FilePorPath(ruta)
	blob, hay, err := st.ObtenerKeyframes(f.ID)
	kf, derr := keyframes.Decodificar(blob)
	if err != nil || !hay || derr != nil || len(kf) < 2 || kf[0] != 0 { // índice rápido: subconjunto de los keyframes reales
		t.Fatalf("keyframes = %v, %v, %v, %v", kf, hay, err, derr)
	}
}

func TestPrepararExtraeSubs(t *testing.T) {
	st, raiz, ffprobe := montarMedia(t)
	ffmpeg, _ := testmedia.Herramientas(t)
	dir := filepath.Join(testmedia.DirTemp(t), "subs")
	o := &OpcionesSubs{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: ffmpeg, Dir: dir}
	if n, e, err := PrepararConSubs(context.Background(), st, ffprobe, o); err != nil || n != 1 || e != 0 {
		t.Fatalf("PrepararConSubs = %d, %d, %v", n, e, err)
	}
	f, _, _ := st.FilePorPath(filepath.Join(raiz, "Peli (2020)", "Peli (2020).mkv"))
	if _, err := os.Stat(filepath.Join(dir, strconv.FormatInt(f.ID, 10), "listo.json")); err != nil {
		t.Fatal(err)
	}
}
