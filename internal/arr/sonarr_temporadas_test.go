package arr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// tempServidor answers the lookup with `lookup` (or with `estado` if not 0) and records the rest.
func tempServidor(t *testing.T, lookup string, estado int) (*httptest.Server, *[]string, *map[string]any) {
	t.Helper()
	var llamadas []string
	var cuerpo map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v3/series/lookup":
			if estado != 0 {
				w.WriteHeader(estado)
				return
			}
			io.WriteString(w, lookup)
		case "/api/v3/qualityprofile":
			io.WriteString(w, `[{"id":4,"name":"Any"}]`)
		case "/api/v3/rootfolder":
			io.WriteString(w, `[{"path":"/series"}]`)
		default:
			llamadas = append(llamadas, r.Method+" "+r.URL.Path)
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &cuerpo)
			w.WriteHeader(201)
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &llamadas, &cuerpo
}

// new series, a single POST with the expected body.
func TestAgregarTemporadasSerieNueva(t *testing.T) {
	srv, llamadas, cuerpo := tempServidor(t, `[{"tvdbId":5,"seasons":[{"seasonNumber":1,"monitored":true},{"seasonNumber":2,"monitored":true}]}]`, 0)
	if err := NuevoSonarr(srv.URL, "k", "", "").AgregarTemporadas(context.Background(), 5, []int{2, 3, 2}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"POST /api/v3/series"}; !reflect.DeepEqual(*llamadas, want) {
		t.Fatalf("calls = %v", *llamadas)
	}
	want := map[string]any{
		"tvdbId": float64(5), "monitored": true, "seasonFolder": true,
		"qualityProfileId": float64(4), "rootFolderPath": "/series",
		"addOptions": map[string]any{"searchForMissingEpisodes": true},
		"seasons": []any{
			map[string]any{"seasonNumber": float64(1), "monitored": false},
			map[string]any{"seasonNumber": float64(2), "monitored": true},
			map[string]any{"seasonNumber": float64(3), "monitored": true},
		},
	}
	if !reflect.DeepEqual(*cuerpo, want) {
		t.Errorf("body = %v", *cuerpo)
	}
}

// empty list without requests; a lookup without a match or a 404 gives ErrNoEncontrado.
func TestAgregarTemporadasErrores(t *testing.T) {
	casos := []struct {
		nombre, lookup string
		estado         int
		temporadas     []int
		noEncontrado   bool
	}{
		{"empty list", `[]`, 0, nil, false},
		{"no match", `[{"tvdbId":9}]`, 0, []int{1}, true},
		{"404", ``, 404, []int{1}, true},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			srv, llamadas, _ := tempServidor(t, c.lookup, c.estado)
			err := NuevoSonarr(srv.URL, "k", "", "").AgregarTemporadas(context.Background(), 5, c.temporadas)
			if err == nil || errors.Is(err, ErrNoEncontrado) != c.noEncontrado {
				t.Fatalf("error = %v", err)
			}
			if len(*llamadas) != 0 {
				t.Errorf("calls = %v, want none", *llamadas)
			}
		})
	}
}

// When extending an existing series, requested seasons missing from seasons are added as monitored.
func TestAgregarTemporadasSerieExistenteAnadeFaltantes(t *testing.T) {
	var llamadas []string
	var put map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llamadas = append(llamadas, r.Method+" "+r.URL.Path)
		switch {
		case r.URL.Path == "/api/v3/series/lookup":
			io.WriteString(w, `[{"tvdbId":5,"id":7}]`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v3/series/7":
			io.WriteString(w, `{"id":7,"monitored":false,"seasons":[{"seasonNumber":1,"monitored":false},{"seasonNumber":2,"monitored":false}]}`)
		case r.Method == http.MethodPut:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &put)
			io.WriteString(w, `{}`)
		default:
			w.WriteHeader(201)
			io.WriteString(w, `{}`)
		}
	}))
	t.Cleanup(srv.Close)
	if err := NuevoSonarr(srv.URL, "k", "", "").AgregarTemporadas(context.Background(), 5, []int{2, 3}); err != nil {
		t.Fatal(err)
	}
	want := []any{
		map[string]any{"seasonNumber": float64(1), "monitored": false},
		map[string]any{"seasonNumber": float64(2), "monitored": true},
		map[string]any{"seasonNumber": float64(3), "monitored": true},
	}
	if !reflect.DeepEqual(put["seasons"], want) || put["monitored"] != true {
		t.Errorf("PUT = %v", put)
	}
	wantLl := []string{"GET /api/v3/series/lookup", "GET /api/v3/series/7", "PUT /api/v3/series/7", "POST /api/v3/command", "POST /api/v3/command"}
	if !reflect.DeepEqual(llamadas, wantLl) {
		t.Errorf("calls = %v", llamadas)
	}
}
