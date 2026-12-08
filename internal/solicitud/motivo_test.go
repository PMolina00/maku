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
	rechazo := fmt.Errorf("petición a /api/v3/movie: %w",
		&net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect: connection refused")})
	casos := []struct {
		nombre string
		err    error
		quiero string
	}{
		{"Radarr", &arr.ErrorHTTP{Codigo: 401, Mensaje: "Unauthorized", Ruta: "/api/v3/movie"}, "Radarr respondió 401: Unauthorized"},
		{"Sonarr", fmt.Errorf("agregando: %w", &arr.ErrorHTTP{Codigo: 500, Ruta: "/api/v3/series"}), "Sonarr respondió 500"},
		{"Radarr", rechazo, "Radarr no responde: connect: connection refused"},
		{"Radarr", fmt.Errorf("petición: %w", context.DeadlineExceeded), "Radarr no responde: tiempo de espera agotado"},
		{"Radarr", errors.New("POST http://radarr:7878/api/v3/movie?apikey=secreta: fallo"), "Radarr: POST … fallo"},
		{"Radarr", errors.New("fallo con api_key=secreta"), "Radarr: fallo con api_key=…"},
	}
	for _, c := range casos {
		if got := motivoEnvio(c.nombre, c.err); got != c.quiero {
			t.Errorf("motivoEnvio(%v) = %q, quería %q", c.err, got, c.quiero)
		}
	}
	largo := motivoEnvio("Radarr", &arr.ErrorHTTP{Codigo: 400, Mensaje: strings.Repeat("ñ", 500)})
	if n := utf8.RuneCountInString(largo); n != maxMotivo || !strings.HasPrefix(largo, "Radarr respondió 400: ñ") {
		t.Errorf("motivo largo de %d caracteres: %q", n, largo)
	}
}
