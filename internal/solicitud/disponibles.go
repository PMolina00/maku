package solicitud

import (
	"context"
	"fmt"
	"slices"
)

// MarcarDisponibles moves to disponible the sent requests whose title is already identified in the library and returns how many it changed.
func (s *Servicio) MarcarDisponibles(ctx context.Context) (int, error) {
	enviadas, err := s.st.SolicitudesPorEstado("enviada")
	if err != nil {
		return 0, fmt.Errorf("reading sent requests: %w", err)
	}
	n := 0
	for _, x := range enviadas {
		_, ok, err := s.st.TituloPorTMDB(x.Kind, x.TMDBID)
		if err != nil {
			return n, fmt.Errorf("querying the library: %w", err)
		}
		if !ok {
			continue
		}
		if alm, ok := s.st.(AlmacenTemporadas); ok && x.Kind == "show" && len(x.Temporadas) > 0 {
			enBib, err := alm.TemporadasEnBiblioteca(x.TMDBID)
			if err != nil {
				return n, fmt.Errorf("library seasons of series %d: %w", x.TMDBID, err)
			}
			if slices.ContainsFunc(x.Temporadas, func(t int) bool { return !slices.Contains(enBib, t) }) {
				continue
			}
		}
		if err := s.st.CambiarEstadoSolicitud(x.ID, "disponible", ""); err != nil {
			return n, fmt.Errorf("marking request %d as available: %w", x.ID, err)
		}
		n++
	}
	return n, nil
}
