package arr

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// acepLlamada is a request received by the fake server.
type acepLlamada struct {
	metodo, ruta string
	cuerpo       map[string]any
}

// acepSonarr simulates Sonarr v3 for AgregarTemporadas and records all requests in order.
type acepSonarr struct {
	mu        sync.Mutex
	llamadas  []acepLlamada
	lookups   []string // successive lookup responses; the last one repeats
	lookupEst int      // lookup status if not 0
	nLookups  int
	postEst   int // POST /series status if not 0
	postBody  string
	putEst    int // PUT status if not 0
}

const acepSerie7 = `{"id":7,"title":"Serie Objetivo","tvdbId":81189,"monitored":false,"extra":{"a":1},
 "seasons":[{"seasonNumber":1,"monitored":true},{"seasonNumber":2,"monitored":false},
            {"seasonNumber":3,"monitored":true},{"seasonNumber":4,"monitored":false},{"seasonNumber":5,"monitored":false}]}`

func (s *acepSonarr) nuevo(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		s.mu.Lock()
		s.llamadas = append(s.llamadas, acepLlamada{r.Method, r.URL.Path, m})
		s.mu.Unlock()
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/v3/series/lookup":
			s.mu.Lock()
			i := s.nLookups
			s.nLookups++
			s.mu.Unlock()
			if s.lookupEst != 0 {
				w.WriteHeader(s.lookupEst)
				io.WriteString(w, `{"message":"no"}`)
				return
			}
			if i >= len(s.lookups) {
				i = len(s.lookups) - 1
			}
			io.WriteString(w, s.lookups[i])
		case r.Method == "GET" && r.URL.Path == "/api/v3/qualityprofile":
			io.WriteString(w, `[{"id":4,"name":"Any"},{"id":6,"name":"HD-1080p"}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/rootfolder":
			io.WriteString(w, `[{"path":"/series"},{"path":"/otras"}]`)
		case r.Method == "GET" && r.URL.Path == "/api/v3/series/7":
			io.WriteString(w, acepSerie7)
		case r.Method == "PUT" && r.URL.Path == "/api/v3/series/7":
			if s.putEst != 0 {
				w.WriteHeader(s.putEst)
				io.WriteString(w, `{"message":"fallo interno"}`)
				return
			}
			w.WriteHeader(202)
			io.WriteString(w, `{}`)
		case r.Method == "POST" && r.URL.Path == "/api/v3/series":
			if s.postEst != 0 {
				w.WriteHeader(s.postEst)
				io.WriteString(w, s.postBody)
				return
			}
			w.WriteHeader(201)
			io.WriteString(w, `{}`)
		case r.Method == "POST" && r.URL.Path == "/api/v3/command":
			w.WriteHeader(201)
			io.WriteString(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// relevantes returns the calls without the helpers (lookup, profile, root).
func (s *acepSonarr) relevantes() []acepLlamada {
	var out []acepLlamada
	for _, l := range s.llamadas {
		switch l.ruta {
		case "/api/v3/series/lookup", "/api/v3/qualityprofile", "/api/v3/rootfolder":
			continue
		}
		out = append(out, l)
	}
	return out
}

func (s *acepSonarr) secuencia() []string {
	var out []string
	for _, l := range s.relevantes() {
		out = append(out, l.metodo+" "+l.ruta)
	}
	return out
}

func acepTemporadas(t *testing.T, c map[string]any) map[int]any {
	t.Helper()
	lista, _ := c["seasons"].([]any)
	out := map[int]any{}
	for _, e := range lista {
		m, _ := e.(map[string]any)
		n, _ := m["seasonNumber"].(float64)
		out[int(n)] = m["monitored"]
	}
	if len(out) != len(lista) {
		t.Fatalf("duplicate or malformed seasons: %v", lista)
	}
	return out
}

// acepVerificarSerieExistente checks GET, PUT and SeasonSearch for seasons 2 and 4.
func acepVerificarSerieExistente(t *testing.T, s *acepSonarr, prefijo []string) {
	t.Helper()
	want := append(append([]string{}, prefijo...),
		"GET /api/v3/series/7", "PUT /api/v3/series/7", "POST /api/v3/command", "POST /api/v3/command")
	if got := s.secuencia(); !reflect.DeepEqual(got, want) {
		t.Fatalf("sequence = %v, want %v", got, want)
	}
	rel := s.relevantes()
	n := len(prefijo)
	put := rel[n+1].cuerpo
	if put["monitored"] != true || put["title"] != "Serie Objetivo" || put["tvdbId"] != float64(81189) {
		t.Errorf("PUT does not preserve/update fields: %v", put)
	}
	if extra, _ := put["extra"].(map[string]any); extra["a"] != float64(1) {
		t.Errorf("PUT does not preserve nested fields: %v", put["extra"])
	}
	wantTemps := map[int]any{1: true, 2: true, 3: true, 4: true, 5: false}
	if got := acepTemporadas(t, put); !reflect.DeepEqual(got, wantTemps) {
		t.Errorf("PUT seasons = %v, want %v", got, wantTemps)
	}
	for i, num := range []float64{2, 4} {
		got := rel[n+2+i].cuerpo
		want := map[string]any{"name": "SeasonSearch", "seriesId": float64(7), "seasonNumber": num}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("command %d = %v, want %v", i, got, want)
		}
	}
}

// new series (lookup without id or with id 0): a single POST /series with the expected body.
func TestAceptacionTemporadasSerieNueva(t *testing.T) {
	casos := []struct{ nombre, lookup string }{
		{"without id", `[{"title":"Otra","tvdbId":999,"seasons":[]},{"title":"Serie Objetivo","tvdbId":81189,"seasons":[{"seasonNumber":0,"monitored":false},{"seasonNumber":1,"monitored":false},{"seasonNumber":2,"monitored":false}]}]`},
		{"id 0", `[{"id":0,"title":"Serie Objetivo","tvdbId":81189,"seasons":[{"seasonNumber":0,"monitored":false},{"seasonNumber":1,"monitored":true},{"seasonNumber":2,"monitored":true}]}]`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			s := &acepSonarr{lookups: []string{c.lookup}}
			srv := s.nuevo(t)
			cli := NuevoSonarr(srv.URL, "k", "", "")
			if err := cli.AgregarTemporadas(context.Background(), 81189, []int{1, 3}); err != nil {
				t.Fatalf("AgregarTemporadas: %v", err)
			}
			if got, want := s.secuencia(), []string{"POST /api/v3/series"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("sequence = %v, want %v", got, want)
			}
			p := s.relevantes()[0].cuerpo
			wantPerfil, _ := cli.resolverPerfil(context.Background(), "")
			wantRaiz, _ := cli.resolverRaiz(context.Background(), "")
			if p["monitored"] != true || p["seasonFolder"] != true {
				t.Errorf("monitored/seasonFolder: %v", p)
			}
			if p["qualityProfileId"] != float64(wantPerfil) || p["rootFolderPath"] != wantRaiz {
				t.Errorf("profile/root: %v", p)
			}
			wantTemps := map[int]any{0: false, 1: true, 2: false, 3: true}
			if got := acepTemporadas(t, p); !reflect.DeepEqual(got, wantTemps) {
				t.Errorf("seasons = %v, want %v", got, wantTemps)
			}
			if got, want := p["addOptions"], map[string]any{"searchForMissingEpisodes": true}; !reflect.DeepEqual(got, want) {
				t.Errorf("addOptions = %v, want %v", got, want)
			}
		})
	}
}

// existing series: GET, PUT preserving fields and one SeasonSearch per season; no POST /series.
func TestAceptacionTemporadasSerieExistente(t *testing.T) {
	s := &acepSonarr{lookups: []string{`[{"id":7,"title":"Serie Objetivo","tvdbId":81189,"seasons":[]}]`}}
	srv := s.nuevo(t)
	if err := NuevoSonarr(srv.URL, "k", "", "").AgregarTemporadas(context.Background(), 81189, []int{2, 4}); err != nil {
		t.Fatalf("AgregarTemporadas: %v", err)
	}
	acepVerificarSerieExistente(t, s, nil)
}

// 400 SeriesExistsValidator on create: second lookup with id 7 and the existing-series path.
func TestAceptacionTemporadasReintentoTrasYaExiste(t *testing.T) {
	s := &acepSonarr{
		lookups: []string{
			`[{"title":"Serie Objetivo","tvdbId":81189,"seasons":[{"seasonNumber":1,"monitored":false}]}]`,
			`[{"id":7,"title":"Serie Objetivo","tvdbId":81189,"seasons":[]}]`,
		},
		postEst:  400,
		postBody: `[{"errorCode":"SeriesExistsValidator","errorMessage":"ya existe"}]`,
	}
	srv := s.nuevo(t)
	if err := NuevoSonarr(srv.URL, "k", "", "").AgregarTemporadas(context.Background(), 81189, []int{2, 4}); err != nil {
		t.Fatalf("AgregarTemporadas: %v", err)
	}
	if s.nLookups != 2 {
		t.Errorf("lookups = %d, want 2", s.nLookups)
	}
	acepVerificarSerieExistente(t, s, []string{"POST /api/v3/series"})
}

// distinguishable errors.
func TestAceptacionTemporadasErrores(t *testing.T) {
	const clave = "clave-secreta-xyz"
	existente := `[{"id":7,"title":"Serie Objetivo","tvdbId":81189,"seasons":[]}]`
	casos := []struct {
		nombre      string
		s           *acepSonarr
		temporadas  []int
		want        string // "noencontrado", "vacio", "http"
		peticiones0 bool
	}{
		{"lookup without results", &acepSonarr{lookups: []string{`[]`}}, []int{1}, "noencontrado", false},
		{"lookup without that tvdbId", &acepSonarr{lookups: []string{`[{"title":"Otra","tvdbId":999,"seasons":[]}]`}}, []int{1}, "noencontrado", false},
		{"lookup 404", &acepSonarr{lookupEst: 404}, []int{1}, "noencontrado", false},
		{"empty seasons", &acepSonarr{lookups: []string{existente}}, []int{}, "vacio", true},
		{"temporadas nil", &acepSonarr{lookups: []string{existente}}, nil, "vacio", true},
		{"500 en el PUT", &acepSonarr{lookups: []string{existente}, putEst: 500}, []int{2}, "http", false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			srv := c.s.nuevo(t)
			err := NuevoSonarr(srv.URL, clave, "", "").AgregarTemporadas(context.Background(), 81189, c.temporadas)
			if err == nil {
				t.Fatal("wanted an error and got nil")
			}
			switch c.want {
			case "noencontrado":
				if !errors.Is(err, ErrNoEncontrado) {
					t.Errorf("error = %v, want ErrNoEncontrado", err)
				}
				if len(c.s.secuencia()) != 0 {
					t.Errorf("nothing but the lookup must be sent: %v", c.s.secuencia())
				}
			case "vacio":
				if len(c.s.llamadas) != 0 {
					t.Errorf("there must be no requests, got %d", len(c.s.llamadas))
				}
			case "http":
				var eh *ErrorHTTP
				if !errors.As(err, &eh) {
					t.Fatalf("error = %v, want *ErrorHTTP", err)
				}
				if eh.Codigo != 500 {
					t.Errorf("code = %d", eh.Codigo)
				}
				if strings.Contains(err.Error(), clave) || strings.Contains(err.Error(), srv.URL) {
					t.Errorf("the error leaks key or URL: %v", err)
				}
				for _, l := range c.s.llamadas {
					if l.ruta == "/api/v3/command" {
						t.Errorf("SeasonSearch must not be sent after the PUT fails")
					}
				}
			}
		})
	}
}
