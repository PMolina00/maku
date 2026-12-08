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

// CA-2: Sonarr implementa la interfaz nueva; Nuevo y Agregador conservan su firma.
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

// tmpSoloAgregador solo implementa Agregador.
type tmpSoloAgregador struct{ agregar int }

func (d *tmpSoloAgregador) Agregar(context.Context, int64) error { d.agregar++; return nil }
func (d *tmpSoloAgregador) Comprobar(context.Context) error      { return nil }

// tmpConTemporadas implementa también AgregadorTemporadas.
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

// CA-1: serie con temporadas usa AgregarTemporadas (una vez, con tvdbID y [1,3]) y nunca Agregar.
func TestAceptacionAprobarTemporadas(t *testing.T) {
	otro := errors.New("boom")
	casos := []struct {
		nombre     string
		err        error
		wantEstado string
		wantMotivo string
	}{
		{"éxito", nil, "enviada", ""},
		{"ya existe", arr.ErrYaExiste, "enviada", ""},
		{"otro error", otro, "fallida", "Sonarr: boom"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			d := &tmpConTemporadas{err: c.err}
			st, _ := aprobarSerie(t, d)
			if d.llamadas != 1 || d.tvdb != 777 || !reflect.DeepEqual(d.temporadas, []int{1, 3}) {
				t.Fatalf("llamadas=%d tvdb=%d temporadas=%v", d.llamadas, d.tvdb, d.temporadas)
			}
			if d.agregar != 0 {
				t.Fatalf("no debía llamar a Agregar")
			}
			if st.estado != c.wantEstado || st.mot != c.wantMotivo {
				t.Fatalf("estado/motivo = %q/%q, quería %q/%q", st.estado, st.mot, c.wantEstado, c.wantMotivo)
			}
		})
	}
}

// CA-1: destino que solo implementa Agregador → fallida con motivo exacto y sin llamar a Agregar.
func TestAceptacionAprobarTemporadasSinSoporte(t *testing.T) {
	d := &tmpSoloAgregador{}
	st, _ := aprobarSerie(t, d)
	if st.estado != "fallida" || st.mot != "Sonarr no admite pedir temporadas sueltas" {
		t.Fatalf("estado/motivo = %q/%q", st.estado, st.mot)
	}
	if d.agregar != 0 {
		t.Fatalf("no debía llamar a Agregar")
	}
}
