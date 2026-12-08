package meta

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// falsoFicha responde con cuerpo y estado fijos y cuenta las peticiones.
func falsoFicha(t *testing.T, estado int, cuerpo string) (*Cliente, *int) {
	t.Helper()
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n++
		w.WriteHeader(estado)
		w.Write([]byte(cuerpo))
	}))
	t.Cleanup(srv.Close)
	return &Cliente{Base: srv.URL, BaseImg: srv.URL, Clave: clave, Idioma: "es-MX", HTTP: srv.Client()}, &n
}

func TestFichaFechaVaciaYGeneros(t *testing.T) {
	c, n := falsoFicha(t, 200, `{"title":"X","overview":"ok","release_date":"","genres":[{"name":"A"},{"name":"B"}]}`)
	f, err := c.Ficha(context.Background(), "movie", 7)
	if err != nil || f.Anio != 0 || strings.Join(f.Generos, ",") != "A,B" || *n != 1 {
		t.Fatalf("ficha: %+v %v (%d peticiones)", f, err, *n)
	}
}

func TestFichaSerieTemporadasOrdenadas(t *testing.T) {
	c, n := falsoFicha(t, 200, `{"name":"S","overview":"ok","first_air_date":"2011-04-17","episode_run_time":[],
		"seasons":[{"season_number":2,"name":"T2","episode_count":10,"air_date":"2012-04-01"},
		{"season_number":0,"name":"Especiales","episode_count":3,"air_date":"2010-12-05"},
		{"season_number":1,"name":"T1","episode_count":10,"air_date":"2011-04-17"}]}`)
	f, err := c.Ficha(context.Background(), "show", 1399)
	want := []TemporadaFicha{{0, "Especiales", 3, 2010}, {1, "T1", 10, 2011}, {2, "T2", 10, 2012}}
	if err != nil || f.Kind != "show" || f.Anio != 2011 || f.Minutos != 0 || !reflect.DeepEqual(f.Temporadas, want) || *n != 1 {
		t.Fatalf("ficha: %+v %v (%d peticiones)", f, err, *n)
	}
}

func TestFichaSerie404(t *testing.T) {
	c, _ := falsoFicha(t, 404, `{}`)
	if _, err := c.Ficha(context.Background(), "show", 1); !errors.Is(err, ErrNoEncontrado) {
		t.Fatalf("err = %v", err)
	}
}

func TestFichaIdiomaEnUSNoRepite(t *testing.T) {
	c, n := falsoFicha(t, 200, `{"title":"X","overview":""}`)
	c.Idioma = "en-US"
	if f, err := c.Ficha(context.Background(), "movie", 7); err != nil || f.Sinopsis != "" || *n != 1 {
		t.Fatalf("ficha: %+v %v (%d peticiones)", f, err, *n)
	}
}
