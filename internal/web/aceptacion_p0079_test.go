package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

func datosSerieP79(temporadas ...string) url.Values {
	v := datosSolP56("show", tmdbSerieP56)
	for _, t := range temporadas {
		v.Add("temporada", t)
	}
	return v
}

func totalSolicitudesP79(t *testing.T, st *store.Store) int {
	t.Helper()
	xs, err := st.SolicitudesPorEstado("pendiente", "enviada", "disponible", "fallida", "rechazada")
	if err != nil {
		t.Fatal(err)
	}
	return len(xs)
}

// temporadasActivasP79 devuelve las temporadas de cada solicitud activa de la serie, ordenadas.
func temporadasActivasP79(t *testing.T, st *store.Store) [][]int {
	t.Helper()
	xs, err := st.SolicitudesActivas("show", tmdbSerieP56)
	if err != nil {
		t.Fatal(err)
	}
	var out [][]int
	for _, x := range xs {
		out = append(out, x.Temporadas)
	}
	sort.Slice(out, func(i, j int) bool { return len(out[i]) > 0 && len(out[j]) > 0 && out[i][0] < out[j][0] })
	return out
}

// monitoreadasP79 devuelve las temporadas con monitored=true del alta enviada a Sonarr.
func monitoreadasP79(t *testing.T, alta map[string]any) []int {
	t.Helper()
	lista, _ := alta["seasons"].([]any)
	var out []int
	for _, x := range lista {
		m, _ := x.(map[string]any)
		if mon, _ := m["monitored"].(bool); mon {
			n, _ := m["seasonNumber"].(float64)
			out = append(out, int(n))
		}
	}
	sort.Ints(out)
	return out
}

// CA-1 y CA-3: serie con temporadas por PedirTemporadas, película por Pedir, duplicado y otra temporada.
func TestAceptacionP79SerieConTemporadas(t *testing.T) {
	e := montarP56(t)
	z := &entornoZ01a{srv: e.srv}

	// CA-1/CA-3: temporada=1&temporada=2 → 303 a /solicitudes y solicitud [1,2].
	est, loc, _ := z.postZ01a(t, e.admin, "/solicitar", datosSerieP79("1", "2"))
	if est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Fatalf("CA-1: show 1,2: %d -> %q, se esperaba 303 a /solicitudes", est, loc)
	}
	if got := temporadasActivasP79(t, e.st); !reflect.DeepEqual(got, [][]int{{1, 2}}) {
		t.Fatalf("CA-3: solicitudes activas %v, se esperaba [[1 2]]", got)
	}
	altas := e.sonarr.todos()
	if len(altas) != 1 {
		t.Fatalf("CA-3: Sonarr recibió %d altas, se esperaba 1", len(altas))
	}
	if got := monitoreadasP79(t, altas[0]); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatalf("CA-3: temporadas monitored %v, se esperaba [1 2]", got)
	}

	// CA-3: repetir el mismo POST da 409 y no crea nada.
	if est, _ := e.postP56(t, e.admin, "/solicitar", datosSerieP79("1", "2")); est != http.StatusConflict {
		t.Fatalf("CA-3: repetido: %d, se esperaba 409", est)
	}
	if n := totalSolicitudesP79(t, e.st); n != 1 {
		t.Fatalf("CA-3: hay %d solicitudes tras el repetido, se esperaba 1", n)
	}

	// CA-3: temporada=3 crea otra solicitud con [3].
	if est, loc, _ := z.postZ01a(t, e.admin, "/solicitar", datosSerieP79("3")); est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Fatalf("CA-3: temporada 3: %d -> %q, se esperaba 303", est, loc)
	}
	if got := temporadasActivasP79(t, e.st); !reflect.DeepEqual(got, [][]int{{1, 2}, {3}}) {
		t.Fatalf("CA-3: solicitudes activas %v, se esperaba [[1 2] [3]]", got)
	}

	// CA-1: película → 303 a /solicitudes y Radarr recibe el alta.
	est, loc, _ = z.postZ01a(t, e.admin, "/solicitar", datosSolP56("movie", tmdbPeliP56))
	if est != http.StatusSeeOther || loc != "/solicitudes" {
		t.Fatalf("CA-1: movie: %d -> %q, se esperaba 303 a /solicitudes", est, loc)
	}
	if n := len(e.radarr.todos()); n != 1 {
		t.Fatalf("CA-1: Radarr recibió %d altas, se esperaba 1", n)
	}
}

// CA-2: errores de una serie.
func TestAceptacionP79Errores(t *testing.T) {
	e := montarP56(t)
	muchas := url.Values{"kind": {"show"}, "tmdb_id": {strconv.Itoa(tmdbSerieP56)}}
	for i := 1; i <= 101; i++ {
		muchas.Add("temporada", strconv.Itoa(i))
	}
	casos := []struct {
		nombre string
		datos  url.Values
		texto  string
	}{
		{"sin temporada con Sonarr", datosSerieP79(), "Elegí al menos una temporada."},
		{"temporada no entera", datosSerieP79("abc"), ""},
		{"temporada negativa", datosSerieP79("-1"), ""},
		{"101 temporadas", muchas, ""},
		{"temporada que la serie no tiene", datosSerieP79("99"), "Esa serie no tiene alguna de las temporadas elegidas."},
		{"una existente y otra no", datosSerieP79("1", "99"), "Esa serie no tiene alguna de las temporadas elegidas."},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			est, cuerpo := e.postP56(t, e.admin, "/solicitar", c.datos)
			if est != http.StatusBadRequest {
				t.Fatalf("CA-2: %d, se esperaba 400", est)
			}
			if c.texto != "" && !strings.Contains(cuerpo, c.texto) {
				t.Fatalf("CA-2: el cuerpo no contiene %q", c.texto)
			}
			if n := totalSolicitudesP79(t, e.st); n != 0 {
				t.Fatalf("CA-2: se crearon %d solicitudes", n)
			}
			if n := len(e.sonarr.todos()); n != 0 {
				t.Fatalf("CA-2: Sonarr recibió %d altas", n)
			}
		})
	}
}

// CA-2: sin Sonarr configurado, una serie (con o sin temporada) da 409, no 400.
func TestAceptacionP79SinSonarr(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "p79.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, Solicitudes: solicitud.Nuevo(st, nil, nil, nil),
	}))
	t.Cleanup(srv.Close)
	z := &entornoZ01a{srv: srv}
	cli := clienteZ01a(t)
	if est, loc, _ := z.postZ01a(t, cli, "/login", url.Values{"usuario": {"admin"}, "clave": {"secreto"}}); est != http.StatusSeeOther {
		t.Fatalf("login: %d -> %q", est, loc)
	}
	for nombre, datos := range map[string]url.Values{"sin temporada": datosSerieP79(), "con temporada": datosSerieP79("1")} {
		est, _, cuerpo := z.postZ01a(t, cli, "/solicitar", datos)
		if est != http.StatusConflict {
			t.Fatalf("CA-2 (%s): %d, se esperaba 409", nombre, est)
		}
		if !strings.Contains(cuerpo, "No hay Radarr/Sonarr configurado para este tipo de título.") {
			t.Fatalf("CA-2 (%s): falta el mensaje de sin destino", nombre)
		}
	}
}
