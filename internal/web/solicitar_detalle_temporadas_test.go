package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/ui"
)

// paginaTemporadas pide el detalle de la serie 1399 o la película 603 con TMDB falso.
func paginaTemporadas(t *testing.T, kind string, sonarr, permiso bool) string {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	tmdb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/3/tv/") {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 1399, "name": "Serie", "seasons": []map[string]any{
				{"season_number": 0, "episode_count": 2}, {"season_number": 1, "episode_count": 10}, {"season_number": 2, "episode_count": 8},
			}})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 603, "title": "Peli"})
	}))
	t.Cleanup(tmdb.Close)
	var son solicitud.Agregador
	if sonarr {
		son = arr.NuevoSonarr("http://127.0.0.1:1", "k", "", "")
	}
	d := Deps{
		Store:       st,
		TMDB:        &meta.Cliente{Base: tmdb.URL, BaseImg: tmdb.URL, Clave: "K", Idioma: "es-MX", HTTP: tmdb.Client()},
		Solicitudes: solicitud.Nuevo(st, nil, arr.NuevoRadarr("http://127.0.0.1:1", "k", "", ""), son),
	}
	id := "1399"
	if kind == "movie" {
		id = "603"
	}
	req := httptest.NewRequest("GET", "/solicitar/"+kind+"/"+id, nil)
	req = req.WithContext(ui.ConVisitante(req.Context(), ui.Visitante{Usuario: "u", Solicitar: permiso}))
	req.SetPathValue("kind", kind)
	req.SetPathValue("tmdbID", id)
	w := httptest.NewRecorder()
	solicitarDetalleGET(d)(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("estado %d, quería 200", w.Code)
	}
	return w.Body.String()
}

func TestDetalleSerieFormularioDeTemporadas(t *testing.T) {
	h := paginaTemporadas(t, "show", true, true)
	for _, s := range []string{
		`<form method="post" action="/solicitar" class="mk-sol-temporadas">`,
		`name="kind" value="show"`, `name="tmdb_id" value="1399"`,
		`<legend>Temporadas</legend>`, `Solicitar temporadas`,
		`Especiales`, `Temporada 1`, `Temporada 2`, `2 episodios`, `10 episodios`, `8 episodios`,
	} {
		if !strings.Contains(h, s) {
			t.Errorf("falta %q", s)
		}
	}
	if n := strings.Count(h, `type="checkbox" name="temporada"`); n != 3 {
		t.Errorf("casillas %d, quería 3", n)
	}
}

func TestDetalleSerieMarcaSoloLaTemporada1(t *testing.T) {
	h := paginaTemporadas(t, "show", true, true)
	if n := strings.Count(h, "checked"); n != 1 || !strings.Contains(h, `value="1" checked`) {
		t.Errorf("debía ir marcada solo la temporada 1 (%d marcadas)", n)
	}
}

func TestDetalleSerieSinFormulario(t *testing.T) {
	casos := []struct {
		nombre, kind    string
		sonarr, permiso bool
		quiere          string
	}{
		{"sin permiso", "show", true, false, "Temporada 1"},
		{"sin Sonarr", "show", false, true, "No disponible: falta configurar Radarr/Sonarr"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			h := paginaTemporadas(t, c.kind, c.sonarr, c.permiso)
			if !strings.Contains(h, c.quiere) || strings.Contains(h, "mk-sol-temporadas") || strings.Contains(h, `name="temporada"`) {
				t.Errorf("se esperaba %q y ningún formulario", c.quiere)
			}
		})
	}
}

func TestDetalleSeriePeliculaSinFormularioDeTemporadas(t *testing.T) {
	h := paginaTemporadas(t, "movie", true, true)
	if strings.Contains(h, "mk-sol-temporadas") || strings.Contains(h, `name="temporada"`) {
		t.Error("la película no debe llevar el formulario de temporadas")
	}
}
