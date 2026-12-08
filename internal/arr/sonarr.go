package arr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// Sonarr es un cliente de la API v3 de Sonarr.
type Sonarr struct {
	Cliente
}

// NuevoSonarr crea un cliente de Sonarr; perfil y raiz vacíos usan los primeros disponibles.
func NuevoSonarr(base, clave, perfil, raiz string) *Sonarr {
	return &Sonarr{nuevoCliente(base, clave, perfil, raiz)}
}

// buscarSerie hace el lookup por tvdbId y devuelve el resultado con coincidencia exacta,
// o ErrNoEncontrado si no hay ninguno (también ante un 404).
func (s *Sonarr) buscarSerie(ctx context.Context, tvdbID int64) (map[string]any, error) {
	var resultados []map[string]any
	err := s.pedir(ctx, http.MethodGet, "/api/v3/series/lookup?term=tvdb:"+strconv.FormatInt(tvdbID, 10), nil, &resultados)
	var eh *ErrorHTTP
	if errors.As(err, &eh) && eh.Codigo == http.StatusNotFound {
		return nil, ErrNoEncontrado
	}
	if err != nil {
		return nil, err
	}
	for _, r := range resultados {
		if n, _ := r["tvdbId"].(float64); int64(n) == tvdbID {
			return r, nil
		}
	}
	return nil, ErrNoEncontrado
}

// Agregar añade a Sonarr la serie con ese id de TVDB y lanza la búsqueda de episodios.
// Devuelve ErrNoEncontrado si el lookup no la halla y ErrYaExiste si ya está en Sonarr.
func (s *Sonarr) Agregar(ctx context.Context, tvdbID int64) error {
	serie, err := s.buscarSerie(ctx, tvdbID)
	if err != nil {
		return err
	}
	var eh *ErrorHTTP
	if id, _ := serie["id"].(float64); id > 0 {
		return ErrYaExiste
	}
	perfil, err := s.resolverPerfil(ctx, s.Perfil)
	if err != nil {
		return err
	}
	raiz, err := s.resolverRaiz(ctx, s.Raiz)
	if err != nil {
		return err
	}
	temporadas, _ := serie["seasons"].([]any)
	for _, t := range temporadas {
		if m, ok := t.(map[string]any); ok {
			m["monitored"] = true
		}
	}
	serie["qualityProfileId"] = perfil
	serie["rootFolderPath"] = raiz
	serie["monitored"] = true
	serie["seasonFolder"] = true
	serie["addOptions"] = map[string]any{"monitor": "all", "searchForMissingEpisodes": true}
	err = s.pedir(ctx, http.MethodPost, "/api/v3/series", serie, nil)
	if errors.As(err, &eh) && eh.Codigo == http.StatusBadRequest && bytes.Contains(eh.Cuerpo, []byte("SeriesExistsValidator")) {
		return fmt.Errorf("%w: %v", ErrYaExiste, err)
	}
	return err
}
