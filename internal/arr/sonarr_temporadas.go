package arr

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"strconv"
)

// AgregarTemporadas monitoriza y busca solo las temporadas pedidas de la serie con ese id de TVDB.
// Devuelve ErrNoEncontrado si el lookup no la halla.
func (s *Sonarr) AgregarTemporadas(ctx context.Context, tvdbID int64, temporadas []int) error {
	if len(temporadas) == 0 {
		return errors.New("arr: no se indicó ninguna temporada")
	}
	pedidas := map[int]bool{}
	orden := []int{}
	for _, n := range temporadas {
		if !pedidas[n] {
			pedidas[n] = true
			orden = append(orden, n)
		}
	}
	serie, err := s.buscarSerie(ctx, tvdbID)
	if err != nil {
		return err
	}
	if id, _ := serie["id"].(float64); id > 0 {
		return s.ampliarSerie(ctx, int64(id), pedidas, orden)
	}
	perfil, err := s.resolverPerfil(ctx, s.Perfil)
	if err != nil {
		return err
	}
	raiz, err := s.resolverRaiz(ctx, s.Raiz)
	if err != nil {
		return err
	}
	vistas := map[int]bool{}
	lista, _ := serie["seasons"].([]any)
	for _, t := range lista {
		if m, ok := t.(map[string]any); ok {
			n, _ := m["seasonNumber"].(float64)
			vistas[int(n)] = true
			m["monitored"] = pedidas[int(n)]
		}
	}
	for _, n := range orden {
		if !vistas[n] {
			lista = append(lista, map[string]any{"seasonNumber": n, "monitored": true})
		}
	}
	serie["seasons"] = lista
	serie["qualityProfileId"] = perfil
	serie["rootFolderPath"] = raiz
	serie["monitored"] = true
	serie["seasonFolder"] = true
	serie["addOptions"] = map[string]any{"searchForMissingEpisodes": true}
	err = s.pedir(ctx, http.MethodPost, "/api/v3/series", serie, nil)
	var eh *ErrorHTTP
	if errors.As(err, &eh) && eh.Codigo == http.StatusBadRequest && bytes.Contains(eh.Cuerpo, []byte("SeriesExistsValidator")) {
		// La serie ya estaba en Sonarr: un segundo lookup debería traer su id.
		otra, errLookup := s.buscarSerie(ctx, tvdbID)
		if errLookup == nil {
			if id, _ := otra["id"].(float64); id > 0 {
				return s.ampliarSerie(ctx, int64(id), pedidas, orden)
			}
		}
	}
	return err
}

// ampliarSerie monitoriza las temporadas pedidas de una serie que ya está en Sonarr y lanza su búsqueda.
func (s *Sonarr) ampliarSerie(ctx context.Context, id int64, pedidas map[int]bool, orden []int) error {
	ruta := "/api/v3/series/" + strconv.FormatInt(id, 10)
	var serie map[string]any
	if err := s.pedir(ctx, http.MethodGet, ruta, nil, &serie); err != nil {
		return err
	}
	serie["monitored"] = true
	vistas := map[int]bool{}
	lista, _ := serie["seasons"].([]any)
	for _, t := range lista {
		if m, ok := t.(map[string]any); ok {
			n, _ := m["seasonNumber"].(float64)
			vistas[int(n)] = true
			if pedidas[int(n)] {
				m["monitored"] = true
			}
		}
	}
	for _, n := range orden {
		if !vistas[n] {
			lista = append(lista, map[string]any{"seasonNumber": n, "monitored": true})
		}
	}
	serie["seasons"] = lista
	if err := s.pedir(ctx, http.MethodPut, ruta, serie, nil); err != nil {
		return err
	}
	for _, n := range orden {
		cmd := map[string]any{"name": "SeasonSearch", "seriesId": id, "seasonNumber": n}
		if err := s.pedir(ctx, http.MethodPost, "/api/v3/command", cmd, nil); err != nil {
			return err
		}
	}
	return nil
}
