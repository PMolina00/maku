package solicitud

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/PMolina00/maku/internal/arr"
)

func TestMotivoEnvio(t *testing.T) {
	rechazo := fmt.Errorf("request to /api/v3/movie: %w",
		&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")})
	casos := []struct {
		nombre string
		err    error
		quiero string
	}{
		{"Radarr", &arr.ErrorHTTP{Codigo: 401, Mensaje: "Unauthorized", Ruta: "/api/v3/movie"}, "Radarr responded 401: Unauthorized"},
		{"Sonarr", fmt.Errorf("adding: %w", &arr.ErrorHTTP{Codigo: 500, Ruta: "/api/v3/series"}), "Sonarr responded 500"},
		{"Radarr", rechazo, "Radarr is not responding: connect: connection refused"},
		{"Radarr", fmt.Errorf("request: %w", context.DeadlineExceeded), "Radarr is not responding: timed out"},
		{"Radarr", errors.New("POST http://radarr:7878/api/v3/movie?apikey=secreta: failure"), "Radarr: POST … failure"},
		{"Radarr", errors.New("failure with api_key=secreta"), "Radarr: failure with api_key=…"},
	}
	for _, c := range casos {
		if got := motivoEnvio(c.nombre, c.err); got != c.quiero {
			t.Errorf("motivoEnvio(%v) = %q, want %q", c.err, got, c.quiero)
		}
	}
	largo := motivoEnvio("Radarr", &arr.ErrorHTTP{Codigo: 400, Mensaje: strings.Repeat("ñ", 500)})
	if n := utf8.RuneCountInString(largo); n != maxMotivo || !strings.HasPrefix(largo, "Radarr responded 400: ñ") {
		t.Errorf("long reason of %d characters: %q", n, largo)
	}
}
