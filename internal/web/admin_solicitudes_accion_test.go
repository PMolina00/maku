package web

import (
	"net/http"
	"testing"
)

// Sin servicio de solicitudes ambas rutas responden 503.
func TestAccionSolicitudSinServicio(t *testing.T) {
	e := nuevoEntornoP37(t)
	casos := []struct {
		ruta   string
		quiere int
	}{
		{"/admin/solicitudes/1/aprobar", http.StatusServiceUnavailable},
		{"/admin/solicitudes/1/reintentar", http.StatusServiceUnavailable},
		{"/admin/solicitudes/1/rechazar", http.StatusServiceUnavailable},
	}
	for _, c := range casos {
		req, _ := http.NewRequest("POST", e.srv.URL+c.ruta, nil)
		req.Header.Set("Origin", e.srv.URL)
		req.AddCookie(e.admin)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != c.quiere {
			t.Errorf("%s: estado %d, quería %d", c.ruta, r.StatusCode, c.quiere)
		}
	}
}
