package solicitud

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// AlmacenTemporadas is the part of the store that gives the per-season coverage of a series.
type AlmacenTemporadas interface {
	SolicitudesActivas(kind string, tmdbID int64) ([]store.Solicitud, error)
	TemporadasEnBiblioteca(tmdbID int64) ([]int, error)
}

var _ AlmacenTemporadas = (*store.Store)(nil)

// ErrSinTemporadas indicates that the season list is empty or has negative numbers.
var ErrSinTemporadas = errors.New("the season list is empty or invalid")

// ErrTemporadaInexistente indicates that a season was requested that the series does not have on TMDB.
var ErrTemporadaInexistente = errors.New("the series does not have that season")

// CatalogoFichas gives the TMDB record with its seasons; if the catalog implements it,
// PedirTemporadas validates the requested seasons against it.
type CatalogoFichas interface {
	Ficha(ctx context.Context, kind string, id int64) (meta.Ficha, error)
}

var _ CatalogoFichas = (*meta.Cliente)(nil)

// Cobertura says which parts of a series are already in the library or requested.
// If SerieEntera, an active request covers the whole series with the status EstadoSerie.
type Cobertura struct {
	SerieEntera bool
	EstadoSerie string
	Temporadas  map[int]string
}

// PedirTemporadas records a request for series tmdbID only with the seasons not yet covered.
func (s *Servicio) PedirTemporadas(ctx context.Context, c store.Cuenta, tmdbID int64, temporadas []int) (store.Solicitud, error) {
	if !c.Solicitar && c.Rol != "admin" {
		return store.Solicitud{}, ErrSinPermiso
	}
	if !s.Disponibilidad("show") {
		return store.Solicitud{}, ErrSinDestino
	}
	if len(temporadas) == 0 || slices.Min(temporadas) < 0 {
		return store.Solicitud{}, ErrSinTemporadas
	}
	cob, err := s.Cobertura(tmdbID)
	if err != nil {
		return store.Solicitud{}, err
	}
	if cob.SerieEntera {
		return store.Solicitud{}, ErrYaSolicitada
	}
	var faltan []int
	todasEnBib := true
	for _, n := range temporadas {
		est, ok := cob.Temporadas[n]
		if !ok {
			faltan = append(faltan, n)
		} else if est != "biblioteca" {
			todasEnBib = false
		}
	}
	if len(faltan) == 0 {
		if todasEnBib {
			return store.Solicitud{}, ErrYaDisponible
		}
		return store.Solicitud{}, ErrYaSolicitada
	}
	slices.Sort(faltan)
	faltan = slices.Compact(faltan)
	var m store.Meta
	if fc, ok := s.tmdb.(CatalogoFichas); ok {
		// If TMDB does not respond the seasons cannot be validated: reject with its error, as when Detalle fails.
		f, err := fc.Ficha(ctx, "show", tmdbID)
		if err != nil {
			return store.Solicitud{}, deCatalogo(err)
		}
		existen := map[int]bool{}
		for _, t := range f.Temporadas {
			existen[t.Numero] = true
		}
		for _, n := range faltan {
			if !existen[n] {
				return store.Solicitud{}, fmt.Errorf("season %d of series %d: %w", n, tmdbID, ErrTemporadaInexistente)
			}
		}
		m = store.Meta{Titulo: f.Titulo, Anio: f.Anio, PosterPath: f.Poster}
	} else if m, err = s.tmdb.Detalle(ctx, "show", tmdbID); err != nil {
		return store.Solicitud{}, deCatalogo(err)
	}
	x := store.Solicitud{CuentaID: c.ID, Kind: "show", TMDBID: tmdbID, Titulo: m.Titulo, Anio: m.Anio, Poster: m.PosterPath,
		Estado: "pendiente", Temporadas: faltan}
	if x.ID, err = s.st.CrearSolicitud(x); err != nil {
		if errors.Is(err, store.ErrSolicitudRepetida) {
			return store.Solicitud{}, ErrYaSolicitada
		}
		return store.Solicitud{}, err
	}
	if !c.AutoAprobar && c.Rol != "admin" {
		return x, nil
	}
	// If sending fails, the request is left as fallida with its reason and returned that way, as in Pedir.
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

// Cobertura computes the per-season coverage of series tmdbID; the library takes precedence over requests.
func (s *Servicio) Cobertura(tmdbID int64) (Cobertura, error) {
	alm, ok := s.st.(AlmacenTemporadas)
	if !ok {
		return Cobertura{}, errors.New("the store does not implement AlmacenTemporadas")
	}
	activas, err := alm.SolicitudesActivas("show", tmdbID)
	if err != nil {
		return Cobertura{}, fmt.Errorf("active requests of series %d: %w", tmdbID, err)
	}
	enBib, err := alm.TemporadasEnBiblioteca(tmdbID)
	if err != nil {
		return Cobertura{}, fmt.Errorf("library seasons of series %d: %w", tmdbID, err)
	}
	c := Cobertura{Temporadas: map[int]string{}}
	for _, x := range activas {
		if len(x.Temporadas) == 0 {
			c.SerieEntera, c.EstadoSerie = true, x.Estado
			continue
		}
		for _, n := range x.Temporadas {
			c.Temporadas[n] = x.Estado
		}
	}
	for _, n := range enBib {
		c.Temporadas[n] = "biblioteca"
	}
	return c, nil
}
