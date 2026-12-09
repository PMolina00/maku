package solicitud

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/PMolina00/maku/internal/arr"
)

const motivoSinTVDB = "TMDB has no TVDB id for this series"

const motivoSinTemporadas = "Sonarr does not support requesting individual seasons"

// maxMotivo is the maximum length, in characters, of the stored reason.
const maxMotivo = 200

var (
	// reURL and reClave strip URLs and key parameters from error texts.
	reURL   = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://\S*`)
	reClave = regexp.MustCompile(`(?i)(api_?key|token)=[^&\s]*`)
)

// sinSecretos removes keys (api_key=, apikey=, token=) from an error text.
func sinSecretos(s string) string {
	return reClave.ReplaceAllString(s, "$1=…")
}

// recortar truncates s to at most maxMotivo characters.
func recortar(s string) string {
	if utf8.RuneCountInString(s) <= maxMotivo {
		return s
	}
	r := []rune(s)
	return string(r[:maxMotivo-1]) + "…"
}

// motivoEnvio summarizes for the admin why sending to nombre (Radarr or Sonarr) failed, without URLs
// or keys and truncated: "Radarr responded 401: Unauthorized", "Radarr is not responding: connect: connection refused".
func motivoEnvio(nombre string, err error) string {
	var eh *arr.ErrorHTTP
	var op *net.OpError
	var ne net.Error
	var m string
	switch {
	case errors.As(err, &eh):
		m = nombre + " responded " + strconv.Itoa(eh.Codigo)
		if eh.Mensaje != "" {
			m += ": " + eh.Mensaje
		}
	case errors.As(err, &op) && op.Err != nil:
		m = nombre + " is not responding: " + op.Err.Error()
	case errors.As(err, &ne) && ne.Timeout():
		m = nombre + " is not responding: timed out"
	default:
		m = nombre + ": " + err.Error()
	}
	return recortar(sinSecretos(reURL.ReplaceAllString(m, "…")))
}

// Aprobar sends a pending or failed request to Radarr or Sonarr and leaves its status as enviada or fallida.
func (s *Servicio) Aprobar(ctx context.Context, id int64) error {
	x, ok, err := s.st.SolicitudPorID(id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoExiste
	}
	if x.Estado != "pendiente" && x.Estado != "fallida" {
		return ErrEstadoInvalido
	}
	destino, destinoID, nombre := s.radarr, x.TMDBID, "Radarr"
	if x.Kind == "show" {
		destino, nombre = s.sonarr, "Sonarr"
		_, tvdb, err := s.tmdb.IDsExternos(ctx, x.Kind, x.TMDBID)
		if err != nil {
			return s.fallar(id, fmt.Errorf("querying ids: %w", err),
				recortar(sinSecretos(reURL.ReplaceAllString("Could not query the ids on TMDB: "+err.Error(), "…"))))
		}
		if tvdb == 0 {
			return s.fallar(id, errors.New(motivoSinTVDB), motivoSinTVDB)
		}
		destinoID = tvdb
	}
	if destino == nil {
		return s.fallar(id, ErrSinDestino, "No Radarr/Sonarr target is configured for this type")
	}
	if x.Kind == "show" && len(x.Temporadas) > 0 {
		dt, ok := destino.(AgregadorTemporadas)
		if !ok {
			return s.fallar(id, errors.New(motivoSinTemporadas), motivoSinTemporadas)
		}
		if err := dt.AgregarTemporadas(ctx, destinoID, x.Temporadas); err != nil && !errors.Is(err, arr.ErrYaExiste) {
			return s.fallar(id, fmt.Errorf("sending to %s: %w", nombre, err), motivoEnvio(nombre, err))
		}
		return s.st.CambiarEstadoSolicitud(id, "enviada", "")
	}
	if err := destino.Agregar(ctx, destinoID); err != nil && !errors.Is(err, arr.ErrYaExiste) {
		return s.fallar(id, fmt.Errorf("sending to %s: %w", nombre, err), motivoEnvio(nombre, err))
	}
	return s.st.CambiarEstadoSolicitud(id, "enviada", "")
}

// Rechazar moves a pending request to rechazada, storing the reason.
func (s *Servicio) Rechazar(ctx context.Context, id int64, motivo string) error {
	x, ok, err := s.st.SolicitudPorID(id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoExiste
	}
	if x.Estado != "pendiente" {
		return ErrEstadoInvalido
	}
	return s.st.CambiarEstadoSolicitud(id, "rechazada", motivo)
}

// fallar sets the request to fallida with a readable reason, logs the full error
// (without keys) and returns the original error.
func (s *Servicio) fallar(id int64, causa error, motivo string) error {
	s.logger().Error("request failed", "id", id, "motivo", motivo, "error", sinSecretos(causa.Error()))
	if err := s.st.CambiarEstadoSolicitud(id, "fallida", motivo); err != nil {
		return err
	}
	return causa
}
