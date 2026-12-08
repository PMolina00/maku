package solicitud_test

import (
	"context"
	"testing"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

type temAlmacen struct {
	solicitud.Almacen
	x      store.Solicitud
	estado string
}

func (a *temAlmacen) SolicitudPorID(int64) (store.Solicitud, bool, error) { return a.x, true, nil }
func (a *temAlmacen) CambiarEstadoSolicitud(_ int64, estado, _ string) error {
	a.estado = estado
	return nil
}

type temCatalogo struct{ solicitud.Catalogo }

func (temCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 777, nil
}

type temDestino struct{ agregar, temporadas int }

func (d *temDestino) Agregar(context.Context, int64) error { d.agregar++; return nil }
func (d *temDestino) Comprobar(context.Context) error      { return nil }
func (d *temDestino) AgregarTemporadas(context.Context, int64, []int) error {
	d.temporadas++
	return nil
}

// Sin temporadas (nil o vacía) se sigue usando Agregar.
func TestAprobarSerieSinTemporadasUsaAgregar(t *testing.T) {
	for nombre, temps := range map[string][]int{"nil": nil, "vacía": {}} {
		t.Run(nombre, func(t *testing.T) {
			d := &temDestino{}
			st := &temAlmacen{x: store.Solicitud{ID: 1, Estado: "pendiente", Kind: "show", TMDBID: 5, Temporadas: temps}}
			if err := solicitud.Nuevo(st, temCatalogo{}, nil, d).Aprobar(context.Background(), 1); err != nil {
				t.Fatal(err)
			}
			if d.agregar != 1 || d.temporadas != 0 || st.estado != "enviada" {
				t.Fatalf("agregar=%d temporadas=%d estado=%q", d.agregar, d.temporadas, st.estado)
			}
		})
	}
}
