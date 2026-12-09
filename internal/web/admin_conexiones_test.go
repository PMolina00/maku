package web

import (
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

func TestGuionPorDefecto(t *testing.T) {
	for _, c := range [][2]string{{"", "—"}, {"5.2.6", "5.2.6"}} {
		if got := guion(c[0]); got != c[1] {
			t.Errorf("guion(%q) = %q, want %q", c[0], got, c[1])
		}
	}
}

func TestUltimoFalloFiltraPorTipo(t *testing.T) {
	st, err := store.Abrir(t.TempDir() + "/f.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Cerrar()
	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "u", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "show", TMDBID: 1, Titulo: "S", Estado: "pendiente"})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.CambiarEstadoSolicitud(id, "fallida", "motivo-serie"); err != nil {
		t.Fatal(err)
	}
	d := Deps{Store: st}
	if got, err := d.ultimoFallo(context.Background(), "movie"); err != nil || got != "" {
		t.Errorf("movie = %q, %v; want empty", got, err)
	}
	if got, err := d.ultimoFallo(context.Background(), "show"); err != nil || !strings.HasPrefix(got, "motivo-serie (") {
		t.Errorf("show = %q, %v", got, err)
	}
}
