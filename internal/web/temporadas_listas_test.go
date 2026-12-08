package web

import (
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

// filasSolicitudes rellena el texto de temporadas según el tipo y las temporadas pedidas.
func TestFilasSolicitudesTemporadas(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/tmp.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	l := []store.Solicitud{
		{CuentaID: cuenta, Kind: "movie", Titulo: "P", Temporadas: []int{1}},
		{CuentaID: cuenta, Kind: "show", Titulo: "S1", Temporadas: []int{0, 1}},
		{CuentaID: cuenta, Kind: "show", Titulo: "S2"},
	}
	filas, err := filasSolicitudes(st, l)
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"", "Temporadas 1 y especiales", "Serie completa"} {
		if filas[i].Temporadas != want {
			t.Errorf("fila %d: %q, quería %q", i, filas[i].Temporadas, want)
		}
	}
}
