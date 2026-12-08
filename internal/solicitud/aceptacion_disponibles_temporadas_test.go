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

// tempEpisodioConArchivo añade a la serie un episodio con archivo en la temporada indicada.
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

// CA-1: una solicitud enviada de [2] no pasa a disponible con solo la T1; con la T2 sí.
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
		t.Fatalf("con solo la T1: MarcarDisponibles = (%d, %v), quería (0, nil)", n, err)
	}
	if e := estado(); e != "enviada" {
		t.Fatalf("con solo la T1: estado = %q, quería enviada", e)
	}

	tempEpisodioConArchivo(t, st, titulo, 2, 1)

	n, err = s.MarcarDisponibles(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("con la T2: MarcarDisponibles = (%d, %v), quería (1, nil)", n, err)
	}
	if e := estado(); e != "disponible" {
		t.Fatalf("con la T2: estado = %q, quería disponible", e)
	}
}
