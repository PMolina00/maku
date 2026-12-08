package arr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersionRespuestaInvalida(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`no es json`))
	}))
	defer srv.Close()
	if v, err := NuevoRadarr(srv.URL, "k", "", "").Version(context.Background()); err == nil {
		t.Fatalf("esperaba error, obtuve %q", v)
	}
}

func TestURLBaseCasosLimite(t *testing.T) {
	casos := []struct{ base, quiero string }{
		{"http://radarr:7878/sub/", "http://radarr:7878/sub"},
		{"http://a:b@sonarr:8989/x?y=1#f", "http://sonarr:8989/x"},
		{"http://[::1", ""},
	}
	for _, c := range casos {
		if got := (&Cliente{Base: c.base}).URLBase(); got != c.quiero {
			t.Errorf("URLBase(%q) = %q, quería %q", c.base, got, c.quiero)
		}
	}
}
