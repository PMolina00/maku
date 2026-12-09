package web

import (
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/web/ui"
)

// Without a session, /solicitudes redirects to /login.
func TestSolicitudesSinSesion(t *testing.T) {
	e := montarP29(t)
	if r, _ := e.get(t, "/solicitudes", nil); !esRedirigeALogin(r) {
		t.Fatalf("without a session: %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
}

func pintarFilas(t *testing.T, filas ...ui.SolicitudVista) string {
	t.Helper()
	var sb strings.Builder
	if err := ui.Solicitudes("/x.css", filas).Render(context.Background(), &sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// Reason on rejected requests and a link only on the resolved available one.
func TestSolicitudesMotivoYEnlace(t *testing.T) {
	rech := ui.NuevaSolicitudVista(context.Background(), "Rech", 2001, "movie", "rechazada", "Ya existe en la biblioteca", 0, 0, false)
	disp := ui.NuevaSolicitudVista(context.Background(), "Disp", 2001, "movie", "disponible", "", 0, 42, false)
	sinFicha := ui.NuevaSolicitudVista(context.Background(), "Sin", 2001, "movie", "disponible", "", 0, 0, false)
	pend := ui.NuevaSolicitudVista(context.Background(), "Pend", 2001, "movie", "pendiente", "", 0, 7, false)
	if p := pintarFilas(t, rech, sinFicha, pend); !strings.Contains(p, "Ya existe en la biblioteca") || strings.Contains(p, `href="/title/`) {
		t.Errorf("rejected without a reason or with an extra link: %s", p)
	}
	if p := pintarFilas(t, disp); !strings.Contains(p, `href="/title/42"`) {
		t.Error("missing link to /title/42")
	}
}

// The technical detail of a failed request is visible only with the administrar permission.
func TestSolicitudesDetalleTecnico(t *testing.T) {
	const detalle = "timeout contacting indexer"
	for _, admin := range []bool{false, true} {
		p := pintarFilas(t, ui.NuevaSolicitudVista(context.Background(), "F", 2001, "movie", "fallida", detalle, 0, 0, admin))
		if strings.Contains(p, detalle) != admin {
			t.Errorf("admin=%v: detail visible=%v", admin, !admin)
		}
	}
}
