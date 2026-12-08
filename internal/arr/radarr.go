package arr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
)

// Radarr es un cliente de la API v3 de Radarr.
type Radarr struct {
	Cliente
}

// NuevoRadarr crea un cliente de Radarr; perfil y raiz vacíos usan los primeros disponibles.
func NuevoRadarr(base, clave, perfil, raiz string) *Radarr {
	return &Radarr{nuevoCliente(base, clave, perfil, raiz)}
}

// Agregar añade a Radarr la película con ese id de TMDB y lanza su búsqueda.
// Devuelve ErrNoEncontrado si el lookup no la halla y ErrYaExiste si ya está en Radarr.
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
