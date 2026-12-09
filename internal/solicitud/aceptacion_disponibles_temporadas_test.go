package solicitud_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

type tempCatalogo struct{}

func (tempCatalogo) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{}, nil
}
func (tempCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

// tempEpisodioConArchivo adds to the series an episode with a file in the given season.
func tempEpisodioConArchivo(t *testing.T, st *store.Store, titleID int64, temporada, episodio int64) {
	t.Helper()
	se, err := st.InsertarSeason(store.Season{TitleID: titleID, Number: temporada})
	if err != nil {
		t.Fatal(err)
	}
	ep, err := st.InsertarEpisode(store.Episode{SeasonID: se, Number: episodio})
	if err != nil {
		t.Fatal(err)
	}
	ruta := fmt.Sprintf("/tmp/serie/t%de%d.mkv", temporada, episodio)
	if _, err := st.InsertarFile(store.File{EpisodeID: ep, Path: ruta, Container: "matroska"}); err != nil {
		t.Fatal(err)
	}
}

// A sent request for [2] does not become disponible with only S1; with S2 it does.
func TestAceptacionDisponiblePorTemporada(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()

	lib, err := st.InsertarLibrary(store.Library{Kind: "show", Root: "/tmp/serie"})
	if err != nil {
		t.Fatal(err)
	}
	titulo, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie", Year: 2020})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: titulo, TmdbID: 500, Titulo: "Serie"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	tempEpisodioConArchivo(t, st, titulo, 1, 1)

	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "show", TMDBID: 500, Titulo: "Serie",
		Estado: "enviada", Temporadas: []int{2}})
	if err != nil {
		t.Fatal(err)
	}
	s := solicitud.Nuevo(st, tempCatalogo{}, nil, nil)

	estado := func() string {
		x, ok, err := st.SolicitudPorID(id)
		if err != nil || !ok {
			t.Fatalf("SolicitudPorID = (%v, %v)", ok, err)
		}
		return x.Estado
	}

	n, err := s.MarcarDisponibles(context.Background())
	if err != nil || n != 0 {
		t.Fatalf("with only S1: MarcarDisponibles = (%d, %v), want (0, nil)", n, err)
	}
	if e := estado(); e != "enviada" {
		t.Fatalf("with only S1: status = %q, want enviada", e)
	}

	tempEpisodioConArchivo(t, st, titulo, 2, 1)

	n, err = s.MarcarDisponibles(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("with S2: MarcarDisponibles = (%d, %v), want (1, nil)", n, err)
	}
	if e := estado(); e != "disponible" {
		t.Fatalf("with S2: status = %q, want disponible", e)
	}
}
