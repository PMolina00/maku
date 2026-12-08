package solicitud

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/arr"
)

const (
	acepClave   = "CLAVE-PRUEBA-CONEX"
	acepUsuario = "usr-secreto"
	acepPass    = "pwd-secreta"
)

// acepDoble implementa solo Agregador (Agregar y Comprobar), sin Version ni URLBase.
type acepDoble struct {
	espera time.Duration // si >0, espera hasta ese tiempo o ctx.Done
	err    error
}

func (d acepDoble) Agregar(context.Context, int64) error { return nil }
func (d acepDoble) Comprobar(ctx context.Context) error {
	if d.espera > 0 {
		select {
		case <-time.After(d.espera):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return d.err
}

// acepArr levanta un servidor que responde codigo en /api/v3/system/status y devuelve un cliente
// con credenciales en la URL base.
func acepArr(t *testing.T, codigo int, version string) *arr.Radarr {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if codigo != 200 {
			http.Error(w, "fallo", codigo)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"version":"` + version + `"}`))
	}))
	t.Cleanup(srv.Close)
	base := strings.Replace(srv.URL, "http://", "http://"+acepUsuario+":"+acepPass+"@", 1)
	return arr.NuevoRadarr(base, acepClave, "", "")
}

func acepSinSecretos(t *testing.T, cs []Conexion) {
	t.Helper()
	for _, c := range cs {
		for _, campo := range []string{c.Nombre, c.URL, c.Estado, c.Version, c.Error} {
			for _, s := range []string{acepClave, acepUsuario, acepPass} {
				if strings.Contains(campo, s) {
					t.Errorf("el campo %q contiene %q (%+v)", campo, s, c)
				}
			}
		}
	}
}

// CA-3: orden, nombres, "sin configurar", "conectado" con Version y URL, y doble solo con Comprobar.
func TestAceptacionConexionesEstados(t *testing.T) {
	r := acepArr(t, 200, "5.2.6")
	s := Nuevo(nil, nil, r, nil)
	cs := s.Conexiones(context.Background())
	if len(cs) != 2 || cs[0].Nombre != "Radarr" || cs[1].Nombre != "Sonarr" {
		t.Fatalf("conexiones = %+v", cs)
	}
	if cs[0].Estado != "conectado" || cs[0].Version != "5.2.6" || cs[0].URL != r.URLBase() || cs[0].Error != "" {
		t.Errorf("Radarr = %+v", cs[0])
	}
	if cs[1].Estado != "sin configurar" {
		t.Errorf("Sonarr nil = %+v", cs[1])
	}

	cs = Nuevo(nil, nil, nil, acepDoble{}).Conexiones(context.Background())
	if len(cs) != 2 || cs[0].Estado != "sin configurar" || cs[1].Estado != "conectado" || cs[1].Version != "" {
		t.Errorf("con doble solo Comprobar = %+v", cs)
	}
	acepSinSecretos(t, cs)
}

// CA-4: un destino lento no retrasa al otro y queda en error; un error HTTP también.
func TestAceptacionConexionesLentoYError(t *testing.T) {
	ini := time.Now()
	cs := Nuevo(nil, nil, acepDoble{espera: 5 * time.Second}, acepDoble{}).Conexiones(context.Background())
	if d := time.Since(ini); d >= 4*time.Second {
		t.Fatalf("tardó %v", d)
	}
	if len(cs) != 2 {
		t.Fatalf("conexiones = %+v", cs)
	}
	if cs[0].Estado != "error" || cs[0].Error != motivoEnvio("Radarr", context.DeadlineExceeded) {
		t.Errorf("lento = %+v", cs[0])
	}
	if cs[1].Estado != "conectado" {
		t.Errorf("inmediato = %+v", cs[1])
	}
	acepSinSecretos(t, cs) // CA-5: timeout

	mal := acepArr(t, 500, "")
	cs = Nuevo(nil, nil, mal, nil).Conexiones(context.Background())
	quiero := motivoEnvio("Radarr", &arr.ErrorHTTP{Codigo: 500, Mensaje: "fallo", Ruta: "/api/v3/system/status"})
	if cs[0].Estado != "error" || cs[0].Error != quiero {
		t.Errorf("error HTTP = %+v, quería Error %q", cs[0], quiero)
	}
	acepSinSecretos(t, cs) // CA-5: error
}

// CA-5: ningún campo contiene la clave ni el usuario o contraseña de la URL base (éxito).
func TestAceptacionConexionesSinSecretos(t *testing.T) {
	cs := Nuevo(nil, nil, acepArr(t, 200, "5.2.6"), acepArr(t, 200, "4.0.1")).Conexiones(context.Background())
	if len(cs) != 2 || cs[0].Estado != "conectado" || cs[1].Estado != "conectado" {
		t.Fatalf("conexiones = %+v", cs)
	}
	acepSinSecretos(t, cs)
}
