package solicitud

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// AlmacenTemporadas es la parte del store que da la cobertura por temporada de una serie.
type AlmacenTemporadas interface {
	SolicitudesActivas(kind string, tmdbID int64) ([]store.Solicitud, error)
	TemporadasEnBiblioteca(tmdbID int64) ([]int, error)
}

var _ AlmacenTemporadas = (*store.Store)(nil)

// ErrSinTemporadas indica que la lista de temporadas está vacía o tiene números negativos.
var ErrSinTemporadas = errors.New("la lista de temporadas está vacía o no es válida")

// ErrTemporadaInexistente indica que se pidió una temporada que la serie no tiene en TMDB.
var ErrTemporadaInexistente = errors.New("la serie no tiene esa temporada")

// CatalogoFichas da la ficha de TMDB con sus temporadas; si el catálogo la implementa,
// PedirTemporadas valida contra ella las temporadas pedidas.
type CatalogoFichas interface {
	Ficha(ctx context.Context, kind string, id int64) (meta.Ficha, error)
}

var _ CatalogoFichas = (*meta.Cliente)(nil)

// Cobertura dice qué partes de una serie ya están en la biblioteca o solicitadas.
// Si SerieEntera, una solicitud activa cubre toda la serie con el estado EstadoSerie.
type Cobertura struct {
	SerieEntera bool
	EstadoSerie string
	Temporadas  map[int]string
}

// PedirTemporadas registra una solicitud de la serie tmdbID solo con las temporadas que aún no están cubiertas.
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
		// Si TMDB no responde no se puede validar: se rechaza con su error, como cuando falla Detalle.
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
				return store.Solicitud{}, fmt.Errorf("temporada %d de la serie %d: %w", n, tmdbID, ErrTemporadaInexistente)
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
	// Si el envío falla, la solicitud queda fallida con su motivo y se devuelve así, como en Pedir.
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

// Cobertura calcula la cobertura por temporada de la serie tmdbID; la biblioteca prevalece sobre las solicitudes.
func (s *Servicio) Cobertura(tmdbID int64) (Cobertura, error) {
	alm, ok := s.st.(AlmacenTemporadas)
	if !ok {
		return Cobertura{}, errors.New("el almacén no implementa AlmacenTemporadas")
	}
	activas, err := alm.SolicitudesActivas("show", tmdbID)
	if err != nil {
		return Cobertura{}, fmt.Errorf("solicitudes activas de la serie %d: %w", tmdbID, err)
	}
	enBib, err := alm.TemporadasEnBiblioteca(tmdbID)
	if err != nil {
		return Cobertura{}, fmt.Errorf("temporadas en biblioteca de la serie %d: %w", tmdbID, err)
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
