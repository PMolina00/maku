package solicitud

import (
	"context"
	"errors"
	"testing"
)

// conexDoble implements Agregador with Version and URLBase.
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

// Version and URLBase are both used and Comprobar is not called; if Version fails, the result is an error.
func TestConexionesUsaVersion(t *testing.T) {
	casos := []struct {
		nombre string
		d      conexDoble
		estado string
		ver    string
		errMsj string
	}{
		{"ok", conexDoble{version: "1.2"}, "conectado", "1.2", ""},
		{"fallo", conexDoble{err: errors.New("broken")}, "error", "", motivoEnvio("Radarr", errors.New("broken"))},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			llamado := false
			c.d.cmpCall = &llamado
			got := Nuevo(nil, nil, c.d, nil).Conexiones(context.Background())[0]
			want := Conexion{"Radarr", "http://host:1", c.estado, c.ver, c.errMsj}
			if got != want {
				t.Errorf("got %+v, want %+v", got, want)
			}
			if llamado {
				t.Error("Comprobar must not be called")
			}
		})
	}
}
