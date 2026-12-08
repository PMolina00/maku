// Package solicitud gestiona las solicitudes de películas y series.
package solicitud

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// Almacen es la parte del store que usa el servicio de solicitudes.
type Almacen interface {
	CrearSolicitud(x store.Solicitud) (int64, error)
	SolicitudPorID(id int64) (store.Solicitud, bool, error)
	SolicitudActiva(kind string, tmdbID int64) (store.Solicitud, bool, error)
	SolicitudesPorEstado(estados ...string) ([]store.Solicitud, error)
	CambiarEstadoSolicitud(id int64, estado, motivo string) error
	TituloPorTMDB(kind string, tmdbID int64) (int64, bool, error)
}

// Catalogo da el detalle de un título en TMDB.
type Catalogo interface {
	Detalle(ctx context.Context, kind string, id int64) (store.Meta, error)
	IDsExternos(ctx context.Context, kind string, id int64) (string, int64, error)
}

// Agregador envía títulos a Radarr o Sonarr.
type Agregador interface {
	Agregar(ctx context.Context, id int64) error
	Comprobar(ctx context.Context) error
}

// Servicio coordina las solicitudes. radarr o sonarr nulos significan "sin configurar".
type Servicio struct {
	st     Almacen
	tmdb   Catalogo
	radarr Agregador
	sonarr Agregador
	log    *slog.Logger
}

// Nuevo crea el servicio de solicitudes.
func Nuevo(st Almacen, tmdb Catalogo, radarr, sonarr Agregador) *Servicio {
	return &Servicio{st: st, tmdb: tmdb, radarr: radarr, sonarr: sonarr}
}

// ConLogger fija el logger con el que se registran los envíos fallidos y devuelve s.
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

// Errores de Pedir.
var (
	ErrSinPermiso   = errors.New("la cuenta no puede solicitar")
	ErrSinDestino   = errors.New("no hay destino configurado para este tipo")
	ErrYaDisponible = errors.New("el título ya está en la biblioteca")
	ErrYaSolicitada = errors.New("ya hay una solicitud activa de este título")
	// ErrCatalogo indica que TMDB no respondió (red, clave o estado no 200) y no se pudo registrar la solicitud.
	ErrCatalogo = errors.New("TMDB no disponible")
)

// deCatalogo envuelve con ErrCatalogo los fallos de TMDB que no son "no encontrado".
func deCatalogo(err error) error {
	if err == nil || errors.Is(err, meta.ErrNoEncontrado) {
		return err
	}
	return fmt.Errorf("%w: %w", ErrCatalogo, err)
}

// Errores de Aprobar.
var (
	ErrNoExiste       = errors.New("la solicitud no existe")
	ErrEstadoInvalido = errors.New("la solicitud no está pendiente ni fallida")
)

// Pedir registra una solicitud pendiente tras comprobar permiso, destino, biblioteca y solicitudes activas.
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
	// Si el envío falla, la solicitud queda fallida con su motivo y se devuelve así (E-11).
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

// Disponibilidad dice si el tipo ("movie" o "show") tiene destino configurado.
func (s *Servicio) Disponibilidad(kind string) bool {
	switch kind {
	case "movie":
		return s.radarr != nil
	case "show":
		return s.sonarr != nil
	}
	return false
}
