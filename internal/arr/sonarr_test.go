package arr

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Internal error cases of Sonarr.Agregar that the acceptance tests do not cover.
func TestSonarrAgregarErroresHTTP(t *testing.T) {
	casos := []struct {
		nombre     string
		metodo     string
		estado     int
		cuerpo     string
		wantNoEnc  bool
		wantHTTP   bool
		wantYaExis bool
	}{
		{"lookup 404", "GET", 404, `{}`, true, false, false},
		{"POST 500", "POST", 500, `boom`, false, true, false},
		{"POST 400 otro validador", "POST", 400, `[{"errorCode":"Otro"}]`, false, true, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.Method == "GET" && r.URL.Path == "/api/v3/series/lookup":
					if c.metodo == "GET" {
						w.WriteHeader(c.estado)
						return
					}
					w.Write([]byte(`[{"tvdbId":81189,"seasons":[]}]`))
				case r.URL.Path == "/api/v3/qualityprofile":
					w.Write([]byte(`[{"id":4,"name":"Any"}]`))
				case r.URL.Path == "/api/v3/rootfolder":
					w.Write([]byte(`[{"path":"/series"}]`))
				case r.Method == "POST":
					w.WriteHeader(c.estado)
					w.Write([]byte(c.cuerpo))
				}
			}))
			defer srv.Close()
			err := NuevoSonarr(srv.URL, "k", "", "").Agregar(context.Background(), 81189)
			var eh *ErrorHTTP
			if err == nil {
				t.Fatal("expected an error")
			}
			if errors.Is(err, ErrNoEncontrado) != c.wantNoEnc {
				t.Errorf("ErrNoEncontrado: error = %v", err)
			}
			if errors.As(err, &eh) != c.wantHTTP {
				t.Errorf("ErrorHTTP: error = %v", err)
			}
			if errors.Is(err, ErrYaExiste) != c.wantYaExis {
				t.Errorf("ErrYaExiste: error = %v", err)
			}
		})
	}
}
