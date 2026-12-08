package solicitud_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

type catalogoVacio struct{}

func (catalogoVacio) Detalle(context.Context, string, int64) (store.Meta, error) {
	return store.Meta{}, nil
}
func (catalogoVacio) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

type almacenTempFalla struct {
	*store.Store
	err error
}

func (a almacenTempFalla) TemporadasEnBiblioteca(int64) ([]int, error) { return nil, a.err }

func TestMarcarDisponiblesErrorTemporadas(t *testing.T) {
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
	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "a", Hash: "x", Rol: "usuario", Activa: true, Creada: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "show", TMDBID: 500, Titulo: "Serie",
		Estado: "enviada", Temporadas: []int{1}}); err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	s := solicitud.Nuevo(almacenTempFalla{st, boom}, catalogoVacio{}, nil, nil)
	n, err := s.MarcarDisponibles(context.Background())
	if !errors.Is(err, boom) || n != 0 {
		t.Fatalf("MarcarDisponibles = (%d, %v), quería (0, boom)", n, err)
	}
}
