package scan

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/testmedia"
)

func TestDosFasesSubtitulosDespues(t *testing.T) {
	st, raiz, ffprobe := montarMedia(t)
	ffmpeg, _ := testmedia.Herramientas(t)
	dir := filepath.Join(testmedia.DirTemp(t), "subs")
	ctx := context.Background()
	if n, e, err := Preparar(ctx, st, ffprobe); err != nil || n != 1 || e != 0 {
		t.Fatalf("fase rápida = %d, %d, %v", n, e, err)
	}
	f, _, _ := st.FilePorPath(filepath.Join(raiz, "Peli (2020)", "Peli (2020).mkv"))
	if ss, _ := st.StreamsDeFile(f.ID); len(ss) == 0 {
		t.Fatal("sin streams tras la fase rápida")
	}
	if _, hay, _ := st.ObtenerKeyframes(f.ID); !hay {
		t.Fatal("sin keyframes tras la fase rápida")
	}
	sub := filepath.Join(dir, strconv.FormatInt(f.ID, 10))
	if _, err := os.Stat(sub); err == nil {
		t.Fatal("el directorio de subtítulos no debía existir aún")
	}
	o := &OpcionesSubs{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: ffmpeg, Dir: dir}
	if e, err := extraerTodos(ctx, st, o, nil); err != nil || e != 0 {
		t.Fatalf("fase lenta = %d, %v", e, err)
	}
	if _, err := os.Stat(filepath.Join(sub, "listo.json")); err != nil {
		t.Fatal(err)
	}
}

func TestPreparacionMasRecientesPrimero(t *testing.T) {
	st, raiz := montar(t)
	viejo, nuevo := filepath.Join(raiz, "Viejo (2001)", "Viejo (2001).mkv"), filepath.Join(raiz, "Nuevo (2022)", "Nuevo (2022).mkv")
	crear(t, raiz, "Viejo (2001)/Viejo (2001).mkv")
	crear(t, raiz, "Nuevo (2022)/Nuevo (2022).mkv")
	os.Chtimes(viejo, time.Unix(1e9, 0), time.Unix(1e9, 0))
	os.Chtimes(nuevo, time.Unix(2e9, 0), time.Unix(2e9, 0))
	escanear(t, st, raiz)
	fs, err := st.FilesSinPreparar()
	if err != nil || len(fs) < 2 {
		t.Fatalf("files = %v, %v", fs, err)
	}
	if fs[0].Path != nuevo || fs[len(fs)-1].Path == nuevo {
		t.Fatalf("orden inesperado: %v", fs)
	}
}

func TestServicioOrdenDeCallbacks(t *testing.T) {
	s := NuevoServicio(nil, nil, "", logDescarte())
	var mu sync.Mutex
	var orden []string
	anotar := func(x string) { mu.Lock(); orden = append(orden, x); mu.Unlock() }
	metaIniciada := make(chan struct{})
	s.escanear = func(context.Context) (Resumen, error) { return Resumen{}, nil }
	s.preparar = func(context.Context) (int, error) {
		select { // la preparación no acaba hasta que los metadatos han empezado
		case <-metaIniciada:
		case <-time.After(5 * time.Second):
			return 0, errors.New("TrasEscanear no corrió en paralelo")
		}
		anotar("preparado")
		return 0, nil
	}
	s.subtitulo = func(context.Context) error { anotar("subtitulos"); return nil }
	s.TrasEscanear(func(context.Context) { anotar("meta"); close(metaIniciada) })
	s.TrasPreparar(func(context.Context) { anotar("trasPreparar") })
	if _, _, err := s.ciclo(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := []string{"meta", "preparado", "trasPreparar", "subtitulos"}; !slices.Equal(orden, want) {
		t.Fatalf("orden = %v, quería %v", orden, want)
	}
}

func TestServicioEstado(t *testing.T) {
	raiz := filepath.Join(string(filepath.Separator), "bib")
	s := NuevoServicio(nil, []string{raiz}, "", logDescarte())
	if e := s.Estado(); e.Fase != FaseInactivo {
		t.Fatalf("fase inicial %q", e.Fase)
	}
	s.escanear = func(context.Context) (Resumen, error) { return Resumen{Nuevos: 3}, nil }
	enMedio, sigue := make(chan Estado), make(chan struct{})
	s.preparar = func(context.Context) (int, error) {
		s.rastro.fase(FasePreparando, 4)
		s.rastro.actual(filepath.Join(raiz, "A", "a.mkv"))
		s.rastro.hecho()
		s.rastro.fallo(filepath.Join(raiz, "A", "a.mkv"), errors.New("roto"))
		enMedio <- s.Estado()
		<-sigue
		return 1, nil
	}
	s.subtitulo = func(context.Context) error { return nil }
	s.rastro.inicioCiclo()
	fin := make(chan struct{})
	go func() { defer close(fin); s.ciclo(context.Background()) }()
	e := <-enMedio
	if e.Fase != FasePreparando || e.Total != 4 || e.Hechos != 1 || e.Errores != 1 || e.Resumen.Nuevos != 3 ||
		e.ArchivoActual != filepath.Join("A", "a.mkv") || len(e.UltimosErrores) != 1 || e.UltimosErrores[0].Error != "roto" {
		t.Fatalf("estado en curso: %+v", e)
	}
	close(sigue)
	<-fin
	s.rastro.finCiclo()
	if e := s.Estado(); e.Fase != FaseInactivo || e.Fin.IsZero() || e.Inicio.IsZero() {
		t.Fatalf("estado final: %+v", e)
	}
}
