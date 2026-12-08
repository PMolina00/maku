package solicitud

import (
	"context"
	"fmt"
	"slices"
)

// MarcarDisponibles pasa a disponible las solicitudes enviadas cuyo título ya está identificado en la biblioteca y devuelve cuántas cambió.
func (s *Servicio) MarcarDisponibles(ctx context.Context) (int, error) {
	enviadas, err := s.st.SolicitudesPorEstado("enviada")
	if err != nil {
		return 0, fmt.Errorf("leyendo solicitudes enviadas: %w", err)
	}
	n := 0
	for _, x := range enviadas {
		_, ok, err := s.st.TituloPorTMDB(x.Kind, x.TMDBID)
		if err != nil {
			return n, fmt.Errorf("consultando la biblioteca: %w", err)
		}
		if !ok {
			continue
		}
		if alm, ok := s.st.(AlmacenTemporadas); ok && x.Kind == "show" && len(x.Temporadas) > 0 {
			enBib, err := alm.TemporadasEnBiblioteca(x.TMDBID)
			if err != nil {
				return n, fmt.Errorf("temporadas en biblioteca de la serie %d: %w", x.TMDBID, err)
			}
			if slices.ContainsFunc(x.Temporadas, func(t int) bool { return !slices.Contains(enBib, t) }) {
				continue
			}
		}
		if err := s.st.CambiarEstadoSolicitud(x.ID, "disponible", ""); err != nil {
			return n, fmt.Errorf("marcando la solicitud %d como disponible: %w", x.ID, err)
		}
		n++
	}
	return n, nil
}
