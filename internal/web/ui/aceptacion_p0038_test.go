package ui

import (
	"context"
	"strings"
	"testing"
)

// CA-1: el botón Solicitar de un resultado está en un formulario POST a /solicitar con kind y tmdb_id.
func TestAceptacionP38CA1FormularioSolicitar(t *testing.T) {
	v := SolicitarVista{Q: "matrix", Resultados: []ResultadoSolicitar{
		{TMDBID: 603, Kind: "movie", Titulo: "Matrix Nueva", Anio: 1999, Sinopsis: "x", Situacion: Solicitar},
	}}
	var sb strings.Builder
	if err := SolicitarPagina("/c.css", v).Render(ConVisitante(context.Background(), Visitante{Usuario: "ana"}), &sb); err != nil {
		t.Fatal(err)
	}
	var encontrado bool
	for _, trozo := range strings.Split(sb.String(), "<form")[1:] {
		f := trozo
		if i := strings.Index(f, "</form>"); i >= 0 {
			f = f[:i]
		}
		if strings.Contains(f, `action="/solicitar"`) && strings.Contains(f, `method="post"`) &&
			strings.Contains(f, `name="kind"`) && strings.Contains(f, `value="movie"`) &&
			strings.Contains(f, `name="tmdb_id"`) && strings.Contains(f, `value="603"`) &&
			strings.Contains(f, "Solicitar</button>") {
			encontrado = true
		}
	}
	if !encontrado {
		t.Errorf("no hay formulario POST /solicitar con kind=movie y tmdb_id=603 y el botón: %s", sb.String())
	}
}
