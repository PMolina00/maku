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

const motivoSinTVDB = "TMDB no tiene el identificador de TVDB"

const motivoSinTemporadas = "Sonarr no admite pedir temporadas sueltas"

// maxMotivo es la longitud máxima, en caracteres, del motivo que se guarda.
const maxMotivo = 200

var (
	// reURL y reClave quitan URLs y parámetros de clave de los textos de error.
	reURL   = regexp.MustCompile(`[a-zA-Z][a-zA-Z0-9+.-]*://\S*`)
	reClave = regexp.MustCompile(`(?i)(api_?key|token)=[^&\s]*`)
)

// sinSecretos quita las claves (api_key=, apikey=, token=) de un texto de error.
func sinSecretos(s string) string {
	return reClave.ReplaceAllString(s, "$1=…")
}

// recortar deja s en maxMotivo caracteres como mucho.
func recortar(s string) string {
	if utf8.RuneCountInString(s) <= maxMotivo {
		return s
	}
	r := []rune(s)
	return string(r[:maxMotivo-1]) + "…"
}

// motivoEnvio resume para el admin por qué falló el envío a nombre (Radarr o Sonarr), sin URLs
// ni claves y recortado: "Radarr respondió 401: Unauthorized", "Radarr no responde: connect: connection refused".
func motivoEnvio(nombre string, err error) string {
	var eh *arr.ErrorHTTP
	var op *net.OpError
	var ne net.Error
	var m string
	switch {
	case errors.As(err, &eh):
		m = nombre + " respondió " + strconv.Itoa(eh.Codigo)
		if eh.Mensaje != "" {
			m += ": " + eh.Mensaje
		}
	case errors.As(err, &op) && op.Err != nil:
		m = nombre + " no responde: " + op.Err.Error()
	case errors.As(err, &ne) && ne.Timeout():
		m = nombre + " no responde: tiempo de espera agotado"
	default:
		m = nombre + ": " + err.Error()
	}
	return recortar(sinSecretos(reURL.ReplaceAllString(m, "…")))
}

// Aprobar envía una solicitud pendiente o fallida a Radarr o Sonarr y deja su estado en enviada o fallida.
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
			return s.fallar(id, fmt.Errorf("consultando identificadores: %w", err),
				recortar(sinSecretos(reURL.ReplaceAllString("No se pudieron consultar los identificadores en TMDB: "+err.Error(), "…"))))
		}
		if tvdb == 0 {
			return s.fallar(id, errors.New(motivoSinTVDB), motivoSinTVDB)
		}
		destinoID = tvdb
	}
	if destino == nil {
		return s.fallar(id, ErrSinDestino, "No hay destino configurado para este tipo")
	}
	if x.Kind == "show" && len(x.Temporadas) > 0 {
		dt, ok := destino.(AgregadorTemporadas)
		if !ok {
			return s.fallar(id, errors.New(motivoSinTemporadas), motivoSinTemporadas)
		}
		if err := dt.AgregarTemporadas(ctx, destinoID, x.Temporadas); err != nil && !errors.Is(err, arr.ErrYaExiste) {
			return s.fallar(id, fmt.Errorf("enviando a %s: %w", nombre, err), motivoEnvio(nombre, err))
		}
		return s.st.CambiarEstadoSolicitud(id, "enviada", "")
	}
	if err := destino.Agregar(ctx, destinoID); err != nil && !errors.Is(err, arr.ErrYaExiste) {
		return s.fallar(id, fmt.Errorf("enviando a %s: %w", nombre, err), motivoEnvio(nombre, err))
	}
	return s.st.CambiarEstadoSolicitud(id, "enviada", "")
}

// Rechazar pasa una solicitud pendiente a rechazada guardando el motivo.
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

// fallar deja la solicitud en fallida con un motivo legible, registra el error completo
// (sin claves) y devuelve el error original.
func (s *Servicio) fallar(id int64, causa error, motivo string) error {
	s.logger().Error("solicitud fallida", "id", id, "motivo", motivo, "error", sinSecretos(causa.Error()))
	if err := s.st.CambiarEstadoSolicitud(id, "fallida", motivo); err != nil {
		return err
	}
	return causa
}
