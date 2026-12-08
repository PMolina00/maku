package solicitud

import (
	"context"
	"errors"
	"testing"
)

// conexDoble implementa Agregador con Version y URLBase.
type conexDoble struct {
	version string
	err     error
	cmpCall *bool
}

func (conexDoble) Agregar(context.Context, int64) error { return nil }
func (d conexDoble) Comprobar(context.Context) error {
	*d.cmpCall = true
	return nil
}
func (d conexDoble) Version(context.Context) (string, error) { return d.version, d.err }
func (conexDoble) URLBase() string                           { return "http://host:1" }

// Con Version y URLBase se usan ambos, y Comprobar no se llama; si Version falla, queda en error.
func TestConexionesUsaVersion(t *testing.T) {
	casos := []struct {
		nombre string
		d      conexDoble
		estado string
		ver    string
		errMsj string
	}{
		{"ok", conexDoble{version: "1.2"}, "conectado", "1.2", ""},
		{"fallo", conexDoble{err: errors.New("roto")}, "error", "", motivoEnvio("Radarr", errors.New("roto"))},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			llamado := false
			c.d.cmpCall = &llamado
			got := Nuevo(nil, nil, c.d, nil).Conexiones(context.Background())[0]
			want := Conexion{"Radarr", "http://host:1", c.estado, c.ver, c.errMsj}
			if got != want {
				t.Errorf("got %+v, quería %+v", got, want)
			}
			if llamado {
				t.Error("no debía llamarse a Comprobar")
			}
		})
	}
}
