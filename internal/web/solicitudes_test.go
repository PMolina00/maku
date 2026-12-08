package web

import (
	"context"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/web/ui"
)

// Sin sesión, /solicitudes redirige a /login.
func TestSolicitudesSinSesion(t *testing.T) {
	e := montarP29(t)
	if r, _ := e.get(t, "/solicitudes", nil); !esRedirigeALogin(r) {
		t.Fatalf("sin sesión: %d -> %q", r.StatusCode, r.Header.Get("Location"))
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

// Motivo en las rechazadas y enlace solo en la disponible resuelta.
func TestSolicitudesMotivoYEnlace(t *testing.T) {
	rech := ui.NuevaSolicitudVista("Rech", 2001, "movie", "rechazada", "Ya existe en la biblioteca", 0, 0, false)
	disp := ui.NuevaSolicitudVista("Disp", 2001, "movie", "disponible", "", 0, 42, false)
	sinFicha := ui.NuevaSolicitudVista("Sin", 2001, "movie", "disponible", "", 0, 0, false)
	pend := ui.NuevaSolicitudVista("Pend", 2001, "movie", "pendiente", "", 0, 7, false)
	if p := pintarFilas(t, rech, sinFicha, pend); !strings.Contains(p, "Ya existe en la biblioteca") || strings.Contains(p, `href="/title/`) {
		t.Errorf("rechazada sin motivo o enlace de más: %s", p)
	}
	if p := pintarFilas(t, disp); !strings.Contains(p, `href="/title/42"`) {
		t.Error("falta el enlace a /title/42")
	}
}

// El detalle técnico de una fallida solo se ve con permiso administrar.
func TestSolicitudesDetalleTecnico(t *testing.T) {
	const detalle = "timeout contacting indexer"
	for _, admin := range []bool{false, true} {
		p := pintarFilas(t, ui.NuevaSolicitudVista("F", 2001, "movie", "fallida", detalle, 0, 0, admin))
		if strings.Contains(p, detalle) != admin {
			t.Errorf("admin=%v: detalle visible=%v", admin, !admin)
		}
	}
}
