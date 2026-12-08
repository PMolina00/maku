package meta

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/store"
)

func abrirStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "m.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	return st
}

func TestCandidatos(t *testing.T) {
	_, c := falso(t)
	cs, err := c.Candidatos(context.Background(), "movie", "Heat", 1995)
	if err != nil || len(cs) != 2 || cs[1].ID != 10 || cs[0].Titulo != "Otra" {
		t.Fatalf("candidatos: %+v %v", cs, err)
	}
	if _, err := c.Candidatos(context.Background(), "movie", "Nada", 0); !errors.Is(err, ErrNoEncontrado) {
		t.Fatalf("sin resultados debe ser ErrNoEncontrado: %v", err)
	}
}

func TestAplicarReemplazaMetadatosImagenesYExtras(t *testing.T) {
	c, _ := falsoExtras(t)
	st := abrirStore(t)
	lib, _ := st.InsertarLibrary(store.Library{Kind: "show", Root: "/r"})
	id, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie Mala"})
	temp, _ := st.InsertarSeason(store.Season{TitleID: id, Number: 1})
	st.InsertarEpisode(store.Episode{SeasonID: temp, Number: 1})
	// Estado anterior: otra identificación con datos de episodio, reparto e imágenes viejas.
	st.GuardarMeta(store.Meta{TitleID: id, TmdbID: 99, Titulo: "Vieja"}, time.Now())
	st.GuardarEpisodio(id, 1, 1, store.EpisodioMeta{Titulo: "Viejo", Miniatura: true}, time.Now())
	st.GuardarReparto(id, []store.Actor{{Nombre: "Viejo"}}, time.Now())
	dir := t.TempDir()
	viejo := filepath.Join(dir, "1", "poster.jpg")
	os.MkdirAll(filepath.Dir(viejo), 0o750)
	os.WriteFile(viejo, []byte("VIEJO"), 0o640)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	if err := c.Aplicar(context.Background(), st, dir, store.Title{ID: id, Kind: "show", Name: "Serie Mala"}, 20, log); err != nil {
		t.Fatal(err)
	}
	m, _ := st.LeerMeta(id)
	if m.Estado != store.MetaIdentificado || m.TmdbID != 20 || m.Titulo != "Serie X" || len(m.Reparto) != 1 || m.Reparto[0].Nombre != "Ana" {
		t.Fatalf("metadatos o reparto sin reemplazar: %+v", m)
	}
	eps, _ := st.EpisodiosMeta(id)
	if e := eps[store.ClaveEp{Temporada: 1, Numero: 1}]; e.Titulo != "Piloto" || !e.Miniatura {
		t.Fatalf("episodio sin reiniciar: %+v", e)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "1", "ep", "1x1.jpg")); err != nil || string(b) != "STILL" {
		t.Fatalf("miniatura nueva: %q %v", b, err)
	}
	// Película: el póster viejo se reemplaza por el nuevo.
	_, cm := falso(t)
	peli, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "X"})
	os.MkdirAll(filepath.Join(dir, "2"), 0o750)
	os.WriteFile(filepath.Join(dir, "2", "poster.jpg"), []byte("VIEJO"), 0o640)
	os.WriteFile(filepath.Join(dir, "2", "otro.jpg"), []byte("VIEJO"), 0o640)
	if err := cm.Aplicar(context.Background(), st, dir, store.Title{ID: peli, Kind: "movie", Name: "X"}, 10, log); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "2", "poster.jpg")); string(b) != "POSTER" {
		t.Fatalf("póster sin reemplazar: %q", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "2", "otro.jpg")); err == nil {
		t.Fatal("quedó una imagen anterior")
	}
	if m, _ := st.LeerMeta(peli); !m.ImagenesListas || m.Titulo != "Fuego" {
		t.Fatalf("película: %+v", m)
	}
}

func TestEleccionManualYQuitadoNoSePisan(t *testing.T) {
	_, c := falso(t)
	st := abrirStore(t)
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/r"})
	elegida, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Sin Anio"})
	quitada, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Sin Anio", Year: 2001})
	dir := t.TempDir()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := c.Aplicar(context.Background(), st, dir, store.Title{ID: elegida, Kind: "movie", Name: "Sin Anio"}, 10, log); err != nil {
		t.Fatal(err)
	}
	if err := Quitar(st, dir, store.Title{ID: quitada, Kind: "movie", Name: "Sin Anio", Year: 2001}); err != nil {
		t.Fatal(err)
	}

	Identificar(context.Background(), st, c, dir, log) // la búsqueda automática daría el id 11

	if m, _ := st.LeerMeta(elegida); m.TmdbID != 10 || m.Estado != store.MetaIdentificado {
		t.Fatalf("la elección manual se pisó: %+v", m)
	}
	m, _ := st.LeerMeta(quitada)
	if m.Estado != store.MetaQuitado || m.TmdbID != 0 || m.Titulo != "" || m.ImagenesListas {
		t.Fatalf("el título quitado debe quedar sin metadatos: %+v", m)
	}
	if _, err := os.Stat(filepath.Join(dir, "2")); err == nil {
		t.Fatal("quedaron imágenes del título quitado")
	}
}
