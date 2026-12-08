package ui

import (
	"context"
	"strings"
	"testing"
)

func TestSolicitarFilas(t *testing.T) {
	fila := func(titulo string, n int) FilaSolicitar {
		f := FilaSolicitar{Titulo: titulo}
		for i := 0; i < n; i++ {
			f.Resultados = append(f.Resultados, ResultadoSolicitar{TMDBID: int64(i + 1), Kind: "movie", Titulo: titulo + "-t"})
		}
		return f
	}
	casos := []struct {
		nombre  string
		filas   []FilaSolicitar
		titulos []string
	}{
		{"dos filas", []FilaSolicitar{fila("Uno", 2), fila("Dos", 1)}, []string{"Uno", "Dos"}},
		{"fila vacía omitida", []FilaSolicitar{fila("Uno", 0), fila("Dos", 1)}, []string{"Dos"}},
		{"sin filas", nil, nil},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			var sb strings.Builder
			v := SolicitarVista{Filas: c.filas}
			if err := SolicitarPagina("/c.css", v).Render(ConVisitante(context.Background(), Visitante{Usuario: "ana"}), &sb); err != nil {
				t.Fatal(err)
			}
			html := sb.String()
			if n := strings.Count(html, `<section class="mk-sol-fila"`); n != len(c.titulos) {
				t.Fatalf("%d filas, quería %d", n, len(c.titulos))
			}
			pos := -1
			for _, ti := range c.titulos {
				i := strings.Index(html, "<h2>"+ti+"</h2>")
				if i <= pos {
					t.Errorf("título %q ausente o desordenado", ti)
				}
				pos = i
			}
		})
	}
}

func TestSolicitarPagina(t *testing.T) {
	largo := strings.Repeat("a", 500)
	res := func(s Situacion, kind string, anio int) []ResultadoSolicitar {
		return []ResultadoSolicitar{{TMDBID: 7, Kind: kind, Titulo: "Algo", Anio: anio, Sinopsis: largo,
			Situacion: s, Ficha: "/title/9", Estado: "pendiente"}}
	}
	casos := []struct {
		nombre     string
		v          SolicitarVista
		contiene   []string
		noContiene []string
	}{
		{"q vacío", SolicitarVista{}, []string{`name="q"`}, []string{"mk-lista", "Sin resultados", `action="/solicitar"`}},
		{"sin resultados", SolicitarVista{Q: "x"}, []string{"Sin resultados"}, []string{"mk-lista"}},
		{"sinopsis recortada y película", SolicitarVista{Q: "x", Resultados: res(YaEsta, "movie", 1999)},
			[]string{strings.Repeat("a", 200) + "…", "1999", "Película"}, []string{strings.Repeat("a", 201)}},
		{"serie sin año", SolicitarVista{Q: "x", Resultados: res(NoDisponible, "show", 0)},
			[]string{"Serie"}, []string{"Película", "· Serie"}},
		{"ya está", SolicitarVista{Q: "x", Resultados: res(YaEsta, "movie", 1)},
			[]string{"Ya está", `href="/title/9"`}, []string{`action="/solicitar"`, "Solicitar</button>"}},
		{"ya solicitada", SolicitarVista{Q: "x", Resultados: res(YaSolicitada, "movie", 1)},
			[]string{"Ya solicitada", "pendiente"}, []string{`action="/solicitar"`, "Solicitar</button>"}},
		{"no disponible", SolicitarVista{Q: "x", Resultados: res(NoDisponible, "movie", 1)},
			[]string{"No disponible: falta configurar Radarr/Sonarr"}, []string{`action="/solicitar"`, "Solicitar</button>"}},
		{"solicitar", SolicitarVista{Q: "x", Resultados: res(Solicitar, "movie", 1)},
			[]string{`method="post"`, `action="/solicitar"`, `name="kind" value="movie"`, `name="tmdb_id" value="7"`, "Solicitar</button>"}, nil},
		{"solicitar serie", SolicitarVista{Q: "x", Resultados: res(Solicitar, "show", 1)},
			[]string{`href="/solicitar/show/7"`, "Elegir temporadas"}, []string{`action="/solicitar"`}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			var sb strings.Builder
			if err := SolicitarPagina("/c.css", c.v).Render(ConVisitante(context.Background(), Visitante{Usuario: "ana"}), &sb); err != nil {
				t.Fatal(err)
			}
			html := sb.String()
			for _, s := range c.contiene {
				if !strings.Contains(html, s) {
					t.Errorf("falta %q", s)
				}
			}
			for _, s := range c.noContiene {
				if strings.Contains(html, s) {
					t.Errorf("sobra %q", s)
				}
			}
		})
	}
}
