// Package solicitud manages movie and series requests.
package solicitud

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// Almacen is the part of the store used by the request service.
type Almacen interface {
	CrearSolicitud(x store.Solicitud) (int64, error)
	SolicitudPorID(id int64) (store.Solicitud, bool, error)
	SolicitudActiva(kind string, tmdbID int64) (store.Solicitud, bool, error)
	SolicitudesPorEstado(estados ...string) ([]store.Solicitud, error)
	CambiarEstadoSolicitud(id int64, estado, motivo string) error
	TituloPorTMDB(kind string, tmdbID int64) (int64, bool, error)
}

// Catalogo gives the details of a title on TMDB.
type Catalogo interface {
	Detalle(ctx context.Context, kind string, id int64) (store.Meta, error)
	IDsExternos(ctx context.Context, kind string, id int64) (string, int64, error)
}

// Agregador sends titles to Radarr or Sonarr.
type Agregador interface {
	Agregar(ctx context.Context, id int64) error
	Comprobar(ctx context.Context) error
}

// Servicio coordinates requests. A nil radarr or sonarr means "not configured".
type Servicio struct {
	st     Almacen
	tmdb   Catalogo
	radarr Agregador
	sonarr Agregador
	log    *slog.Logger
}

// Nuevo creates the request service.
func Nuevo(st Almacen, tmdb Catalogo, radarr, sonarr Agregador) *Servicio {
	return &Servicio{st: st, tmdb: tmdb, radarr: radarr, sonarr: sonarr}
}

// ConLogger sets the logger used to record failed sends and returns s.
func (s *Servicio) ConLogger(l *slog.Logger) *Servicio {
	s.log = l
	return s
}

func (s *Servicio) logger() *slog.Logger {
	if s.log == nil {
		return slog.Default()
	}
	return s.log
}

// Errors of Pedir.
var (
	ErrSinPermiso   = errors.New("the account cannot make requests")
	ErrSinDestino   = errors.New("no target configured for this type")
	ErrYaDisponible = errors.New("the title is already in the library")
	ErrYaSolicitada = errors.New("there is already an active request for this title")
	// ErrCatalogo indicates that TMDB did not respond (network, key or non-200 status) and the request could not be recorded.
	ErrCatalogo = errors.New("TMDB unavailable")
)

// deCatalogo wraps with ErrCatalogo the TMDB failures that are not "not found".
func deCatalogo(err error) error {
	if err == nil || errors.Is(err, meta.ErrNoEncontrado) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrCatalogo, err)
}

// Errors of Aprobar.
var (
	ErrNoExiste       = errors.New("the request does not exist")
	ErrEstadoInvalido = errors.New("the request is neither pending nor failed")
)

// Pedir records a pending request after checking permission, target, library and active requests.
func (s *Servicio) Pedir(ctx context.Context, c store.Cuenta, kind string, tmdbID int64) (store.Solicitud, error) {
	if !c.Solicitar && c.Rol != "admin" {
		return store.Solicitud{}, ErrSinPermiso
	}
	if !s.Disponibilidad(kind) {
		return store.Solicitud{}, ErrSinDestino
	}
	if _, ok, err := s.st.TituloPorTMDB(kind, tmdbID); err != nil {
		return store.Solicitud{}, err
	} else if ok {
		return store.Solicitud{}, ErrYaDisponible
	}
	if _, ok, err := s.st.SolicitudActiva(kind, tmdbID); err != nil {
		return store.Solicitud{}, err
	} else if ok {
		return store.Solicitud{}, ErrYaSolicitada
	}
	m, err := s.tmdb.Detalle(ctx, kind, tmdbID)
	if err != nil {
		return store.Solicitud{}, deCatalogo(err)
	}
	x := store.Solicitud{CuentaID: c.ID, Kind: kind, TMDBID: tmdbID, Titulo: m.Titulo, Anio: m.Anio, Poster: m.PosterPath, Estado: "pendiente"}
	if x.ID, err = s.st.CrearSolicitud(x); err != nil {
		if errors.Is(err, store.ErrSolicitudRepetida) {
			return store.Solicitud{}, ErrYaSolicitada
		}
		return store.Solicitud{}, err
	}
	if !c.AutoAprobar && c.Rol != "admin" {
		return x, nil
	}
	// If sending fails, the request is left as fallida with its reason and returned that way.
	_ = s.Aprobar(ctx, x.ID)
	final, ok, err := s.st.SolicitudPorID(x.ID)
	if err != nil {
		return store.Solicitud{}, err
	}
	if !ok {
		return store.Solicitud{}, ErrNoExiste
	}
	return final, nil
}

// Disponibilidad says whether the type ("movie" or "show") has a target configured.
func (s *Servicio) Disponibilidad(kind string) bool {
	switch kind {
	case "movie":
		return s.radarr != nil
	case "show":
		return s.sonarr != nil
	}
	return false
}
