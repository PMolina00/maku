package solicitud_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// Sonarr implements the interface; Nuevo and Agregador keep their signature.
var (
	_ solicitud.AgregadorTemporadas = (*arr.Sonarr)(nil)
	_ solicitud.Agregador           = (*arr.Sonarr)(nil)
	_                               = solicitud.Nuevo
)

type tmpAlmacen struct {
	solicitud.Almacen
	x           store.Solicitud
	estado, mot string
}

func (a *tmpAlmacen) SolicitudPorID(int64) (store.Solicitud, bool, error) { return a.x, true, nil }
func (a *tmpAlmacen) CambiarEstadoSolicitud(_ int64, estado, motivo string) error {
	a.estado, a.mot = estado, motivo
	return nil
}

type tmpCatalogo struct{ solicitud.Catalogo }

func (tmpCatalogo) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 777, nil
}

// tmpSoloAgregador implements only Agregador.
type tmpSoloAgregador struct{ agregar int }

func (d *tmpSoloAgregador) Agregar(context.Context, int64) error { d.agregar++; return nil }
func (d *tmpSoloAgregador) Comprobar(context.Context) error      { return nil }

// tmpConTemporadas also implements AgregadorTemporadas.
type tmpConTemporadas struct {
	tmpSoloAgregador
	err        error
	llamadas   int
	tvdb       int64
	temporadas []int
}

func (d *tmpConTemporadas) AgregarTemporadas(_ context.Context, tvdb int64, temps []int) error {
	d.llamadas++
	d.tvdb, d.temporadas = tvdb, temps
	return d.err
}

func aprobarSerie(t *testing.T, d solicitud.Agregador) (*tmpAlmacen, error) {
	t.Helper()
	st := &tmpAlmacen{x: store.Solicitud{ID: 1, Estado: "pendiente", Kind: "show", TMDBID: 5, Temporadas: []int{1, 3}}}
	err := solicitud.Nuevo(st, tmpCatalogo{}, nil, d).Aprobar(context.Background(), 1)
	return st, err
}

// a series with seasons uses AgregarTemporadas (once, with tvdbID and [1,3]) and never Agregar.
func TestAceptacionAprobarTemporadas(t *testing.T) {
	otro := errors.New("boom")
	casos := []struct {
		nombre     string
		err        error
		wantEstado string
		wantMotivo string
	}{
		{"success", nil, "enviada", ""},
		{"already exists", arr.ErrYaExiste, "enviada", ""},
		{"otro error", otro, "fallida", "Sonarr: boom"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			d := &tmpConTemporadas{err: c.err}
			st, _ := aprobarSerie(t, d)
			if d.llamadas != 1 || d.tvdb != 777 || !reflect.DeepEqual(d.temporadas, []int{1, 3}) {
				t.Fatalf("calls=%d tvdb=%d temporadas=%v", d.llamadas, d.tvdb, d.temporadas)
			}
			if d.agregar != 0 {
				t.Fatalf("must not call Agregar")
			}
			if st.estado != c.wantEstado || st.mot != c.wantMotivo {
				t.Fatalf("status/reason = %q/%q, want %q/%q", st.estado, st.mot, c.wantEstado, c.wantMotivo)
			}
		})
	}
}

// a target that implements only Agregador -> fallida with the exact reason and without calling Agregar.
func TestAceptacionAprobarTemporadasSinSoporte(t *testing.T) {
	d := &tmpSoloAgregador{}
	st, _ := aprobarSerie(t, d)
	if st.estado != "fallida" || st.mot != "Sonarr does not support requesting individual seasons" {
		t.Fatalf("status/reason = %q/%q", st.estado, st.mot)
	}
	if d.agregar != 0 {
		t.Fatalf("must not call Agregar")
	}
}
