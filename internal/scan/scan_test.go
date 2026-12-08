package scan

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

func crear(t *testing.T, raiz, rel string) string {
	t.Helper()
	p := filepath.Join(raiz, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func montar(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	raiz := t.TempDir()
	crear(t, raiz, "Título (2019)/Título (2019).mkv")
	crear(t, raiz, "Serie/Season 1/Serie - S01E01.mkv")
	crear(t, raiz, "Serie/Season 1/Serie - S01E02.mkv")
	return st, raiz
}

func escanear(t *testing.T, st *store.Store, raiz string) Resumen {
	t.Helper()
	r, err := Escanear(context.Background(), st, []string{raiz})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func cuenta(t *testing.T, st *store.Store, tabla string) int {
	t.Helper()
	n, err := st.Contar(tabla)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRelaciones(t *testing.T) {
	st, raiz := montar(t)
	r := escanear(t, st, raiz)
	if r.Nuevos != 3 || r.Errores != 0 {
		t.Fatalf("resumen inesperado: %+v", r)
	}
	for tabla, want := range map[string]int{"title": 2, "season": 1, "episode": 2, "file": 3} {
		if got := cuenta(t, st, tabla); got != want {
			t.Errorf("%s: %d, quería %d", tabla, got, want)
		}
	}
	f, ok, _ := st.FilePorPath(filepath.Join(raiz, "Serie/Season 1/Serie - S01E02.mkv"))
	if !ok || f.EpisodeID == 0 || f.TitleID != 0 {
		t.Errorf("el episodio debe colgar de un episode: %+v", f)
	}
}

func TestReescaneoSinCambios(t *testing.T) {
	st, raiz := montar(t)
	escanear(t, st, raiz)
	r := escanear(t, st, raiz)
	if r != (Resumen{SinCambios: 3}) {
		t.Fatalf("resumen inesperado: %+v", r)
	}
}

func TestCambioActualiza(t *testing.T) {
	st, raiz := montar(t)
	escanear(t, st, raiz)
	p := filepath.Join(raiz, "Título (2019)/Título (2019).mkv")
	if err := os.Chtimes(p, time.Now(), time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	r := escanear(t, st, raiz)
	if r.Actualizados != 1 || r.SinCambios != 2 {
		t.Fatalf("resumen inesperado: %+v", r)
	}
}

func TestBorradoLimpiaHuerfanos(t *testing.T) {
	st, raiz := montar(t)
	escanear(t, st, raiz)
	os.Remove(filepath.Join(raiz, "Serie/Season 1/Serie - S01E01.mkv"))
	os.Remove(filepath.Join(raiz, "Serie/Season 1/Serie - S01E02.mkv"))
	r := escanear(t, st, raiz)
	if r.Borrados != 2 {
		t.Fatalf("resumen inesperado: %+v", r)
	}
	for tabla, want := range map[string]int{"title": 1, "season": 0, "episode": 0, "file": 1} {
		if got := cuenta(t, st, tabla); got != want {
			t.Errorf("%s: %d, quería %d", tabla, got, want)
		}
	}
}

func TestIgnoraNoVideoYOcultos(t *testing.T) {
	st, raiz := montar(t)
	crear(t, raiz, "Título (2019)/notas.txt")
	crear(t, raiz, ".oculta/Otra (2020)/Otra (2020).mkv")
	crear(t, raiz, "Título (2019)/.Oculto (2021).mkv")
	r := escanear(t, st, raiz)
	if r.Nuevos != 3 || r.Errores != 0 {
		t.Fatalf("resumen inesperado: %+v", r)
	}
}

// Una raíz vacía o ilegible (NFS sin montar) no debe vaciar la base.
func TestRaizVaciaNoBorra(t *testing.T) {
	st, raiz := montar(t)
	escanear(t, st, raiz)
	if err := os.RemoveAll(raiz); err != nil {
		t.Fatal(err)
	}
	if _, err := Escanear(context.Background(), st, []string{raiz}); err == nil {
		t.Fatal("se esperaba error con la raíz inexistente")
	}
	if err := os.MkdirAll(raiz, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Escanear(context.Background(), st, []string{raiz}); err == nil {
		t.Fatal("se esperaba error con la raíz vacía")
	}
	if got := cuenta(t, st, "file"); got != 3 {
		t.Errorf("file: %d, quería 3", got)
	}
}

func TestSinClasificar(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	raiz := t.TempDir()
	crear(t, raiz, "a/ .mkv")
	crear(t, raiz, "b/ .mkv")
	r := escanear(t, st, raiz)
	if r.SinClasificar != 2 || r.Errores != 0 || r.Nuevos != 0 {
		t.Fatalf("resumen: %+v", r)
	}
	ts, err := st.TitulosPorNombre()
	if err != nil || len(ts) != 2 || !ts[0].SinClasificar || ts[0].Kind != "movie" {
		t.Fatalf("títulos: %+v %v", ts, err)
	}
	if ts[0].Name == ts[1].Name {
		t.Errorf("nombres inesperados: %q %q", ts[0].Name, ts[1].Name)
	}
	r = escanear(t, st, raiz)
	if r.SinCambios != 2 || r.SinClasificar != 0 || cuenta(t, st, "title") != 2 || cuenta(t, st, "file") != 2 {
		t.Errorf("re-escaneo duplicó: %+v", r)
	}
}
