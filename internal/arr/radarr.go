package arr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// Radarr is a client of the Radarr v3 API.
type Radarr struct {
	Cliente
}

// NuevoRadarr creates a Radarr client; an empty perfil or raiz uses the first available.
func NuevoRadarr(base, clave, perfil, raiz string) *Radarr {
	return &Radarr{nuevoCliente(base, clave, perfil, raiz)}
}

// Agregar adds the movie with that TMDB id to Radarr and triggers its search.
// It returns ErrNoEncontrado if the lookup does not find it and ErrYaExiste if it is already in Radarr.
func (r *Radarr) Agregar(ctx context.Context, tmdbID int64) error {
	var peli map[string]any
	err := r.pedir(ctx, http.MethodGet, "/api/v3/movie/lookup/tmdb?tmdbId="+strconv.FormatInt(tmdbID, 10), nil, &peli)
	var eh *ErrorHTTP
	if errors.As(err, &eh) && eh.Codigo == http.StatusNotFound {
		return ErrNoEncontrado
	}
	if err != nil {
		return err
	}
	if n, _ := peli["tmdbId"].(float64); n == 0 {
		return ErrNoEncontrado
	}
	if id, _ := peli["id"].(float64); id != 0 {
		return ErrYaExiste
	}
	perfil, err := r.resolverPerfil(ctx, r.Perfil)
	if err != nil {
		return err
	}
	raiz, err := r.resolverRaiz(ctx, r.Raiz)
	if err != nil {
		return err
	}
	peli["qualityProfileId"] = perfil
	peli["rootFolderPath"] = raiz
	peli["monitored"] = true
	peli["addOptions"] = map[string]any{"searchForMovie": true}
	err = r.pedir(ctx, http.MethodPost, "/api/v3/movie", peli, nil)
	if errors.As(err, &eh) && eh.Codigo == http.StatusBadRequest && bytes.Contains(eh.Cuerpo, []byte("MovieExistsValidator")) {
		return fmt.Errorf("%w: %v", ErrYaExiste, err)
	}
	return err
}
