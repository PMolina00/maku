package arr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// Sonarr is a client of the Sonarr v3 API.
type Sonarr struct {
	Cliente
}

// NuevoSonarr creates a Sonarr client; an empty perfil or raiz uses the first available.
func NuevoSonarr(base, clave, perfil, raiz string) *Sonarr {
	return &Sonarr{nuevoCliente(base, clave, perfil, raiz)}
}

// buscarSerie does the lookup by tvdbId and returns the exact match,
// or ErrNoEncontrado if there is none (also on a 404).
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

// Agregar adds the series with that TVDB id to Sonarr and triggers the episode search.
// It returns ErrNoEncontrado if the lookup does not find it and ErrYaExiste if it is already in Sonarr.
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
