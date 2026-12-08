package web

import (
	"net/http"
	"net/url"
	"reflect"
	"sort"
	"testing"
)

// CA-3: temporadas 1 y 2 crean una solicitud [1,2] y Sonarr monitoriza solo esas; repetir da 409; la 3 crea otra.
func TestSolicitarPostSerieTemporadasV214(t *testing.T) {
	e := montarP56(t)
	pedir := func(temps ...string) (int, string) {
		d := datosSolP56("show", tmdbSerieP56)
		d["temporada"] = temps
		return e.postP56(t, e.admin, "/solicitar", url.Values(d))
	}
	activas := func() [][]int {
		xs, err := e.st.SolicitudesActivas("show", tmdbSerieP56)
		if err != nil {
			t.Fatal(err)
		}
		var out [][]int
		for _, x := range xs {
			out = append(out, x.Temporadas)
		}
		sort.Slice(out, func(i, j int) bool { return out[i][0] < out[j][0] })
		return out
	}

	if est, _ := pedir("1", "2"); est != http.StatusSeeOther {
		t.Fatalf("1,2: %d, se esperaba 303", est)
	}
	if got := activas(); !reflect.DeepEqual(got, [][]int{{1, 2}}) {
		t.Fatalf("activas %v, se esperaba [[1 2]]", got)
	}
	altas := e.sonarr.todos()
	if len(altas) != 1 {
		t.Fatalf("Sonarr recibió %d altas, se esperaba 1", len(altas))
	}
	var mon []int
	lista, _ := altas[0]["seasons"].([]any)
	for _, x := range lista {
		m, _ := x.(map[string]any)
		if ok, _ := m["monitored"].(bool); ok {
			n, _ := m["seasonNumber"].(float64)
			mon = append(mon, int(n))
		}
	}
	sort.Ints(mon)
	if !reflect.DeepEqual(mon, []int{1, 2}) {
		t.Fatalf("monitored %v, se esperaba [1 2]", mon)
	}

	if est, _ := pedir("1", "2"); est != http.StatusConflict {
		t.Fatalf("repetido: %d, se esperaba 409", est)
	}
	if est, _ := pedir("3"); est != http.StatusSeeOther {
		t.Fatalf("temporada 3: %d, se esperaba 303", est)
	}
	if got := activas(); !reflect.DeepEqual(got, [][]int{{1, 2}, {3}}) {
		t.Fatalf("activas %v, se esperaba [[1 2] [3]]", got)
	}
}

// La temporada 0 (especiales) es un valor válido.
func TestSolicitarPostTemporadaCero(t *testing.T) {
	e := montarP56(t)
	datos := datosSolP56("show", tmdbSerieP56)
	datos.Set("temporada", "0")
	if est, _ := e.postP56(t, e.admin, "/solicitar", datos); est != http.StatusSeeOther {
		t.Fatalf("temporada=0: %d, se esperaba 303", est)
	}
	xs, err := e.st.SolicitudesActivas("show", tmdbSerieP56)
	if err != nil {
		t.Fatal(err)
	}
	if len(xs) != 1 || !reflect.DeepEqual(xs[0].Temporadas, []int{0}) {
		t.Fatalf("solicitudes activas %v, se esperaba una con [0]", xs)
	}
}
