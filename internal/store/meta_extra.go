package store

import (
	"encoding/json"
	"fmt"
	"time"
)

// Actor is a member of a title's cast.
type Actor struct {
	Nombre    string `json:"n"`
	Personaje string `json:"p"`
}

// EpisodioMeta is the TMDB data of an episode. Miniatura indicates that ep/<T>x<E>.jpg is on disk.
type EpisodioMeta struct {
	Titulo, Descripcion, Fecha string
	Minutos                    int
	Miniatura                  bool
}

// ClaveEp identifies an episode by season and number.
type ClaveEp struct{ Temporada, Numero int64 }

// TitulosConExtras returns identified titles missing cast (retried every 7 days) or episode
// data (shows whose episodes were never requested, or have no data and were requested over 7 days ago).
func (s *Store) TitulosConExtras(ahora time.Time) ([]Title, error) {
	lim := ahora.Add(-reintentoNoEncontr).Unix()
	filas, err := s.db.Query(`SELECT id, kind, name FROM title
		WHERE sin_clasificar=0 AND meta_estado=1 AND tmdb_id IS NOT NULL AND (
		  (meta_extra_ok=0 AND meta_extra_intento<?) OR
		  (kind='show' AND EXISTS (SELECT 1 FROM episode e JOIN season s ON s.id=e.season_id
		     WHERE s.title_id=title.id AND (e.ep_intento=0 OR (e.ep_meta=0 AND e.ep_intento<?)))))
		ORDER BY id`, lim, lim)
	if err != nil {
		return nil, fmt.Errorf("query titles with pending data: %w", err)
	}
	defer filas.Close()
	var res []Title
	for filas.Next() {
		var t Title
		if err := filas.Scan(&t.ID, &t.Kind, &t.Name); err != nil {
			return nil, fmt.Errorf("read title with pending data: %w", err)
		}
		res = append(res, t)
	}
	return res, filas.Err()
}

// TemporadasPendientes lists the season numbers with episodes still to request from TMDB.
func (s *Store) TemporadasPendientes(titleID int64, ahora time.Time) ([]int64, error) {
	filas, err := s.db.Query(`SELECT DISTINCT s.number FROM episode e JOIN season s ON s.id=e.season_id
		WHERE s.title_id=? AND (e.ep_intento=0 OR (e.ep_meta=0 AND e.ep_intento<?)) ORDER BY s.number`,
		titleID, ahora.Add(-reintentoNoEncontr).Unix())
	if err != nil {
		return nil, fmt.Errorf("pending seasons of %d: %w", titleID, err)
	}
	defer filas.Close()
	var res []int64
	for filas.Next() {
		var n int64
		if err := filas.Scan(&n); err != nil {
			return nil, fmt.Errorf("read pending season: %w", err)
		}
		res = append(res, n)
	}
	return res, filas.Err()
}

// GuardarEpisodio stores the TMDB data of the episode (if it exists in the library).
func (s *Store) GuardarEpisodio(titleID, temporada, numero int64, m EpisodioMeta, ahora time.Time) error {
	still := 0
	if m.Miniatura {
		still = 1
	}
	_, err := s.db.Exec(`UPDATE episode SET ep_meta=1, ep_intento=?, ep_titulo=?, ep_desc=?, ep_fecha=?, ep_minutos=?, ep_still=?
		WHERE number=? AND season_id=(SELECT id FROM season WHERE title_id=? AND number=?)`,
		ahora.Unix(), m.Titulo, m.Descripcion, m.Fecha, m.Minutos, still, numero, titleID, temporada)
	if err != nil {
		return fmt.Errorf("save episode S%dE%d of %d: %w", temporada, numero, titleID, err)
	}
	return nil
}

// MarcarTemporadaIntentada records the season request on the episodes that still have no data.
func (s *Store) MarcarTemporadaIntentada(titleID, temporada int64, ahora time.Time) error {
	_, err := s.db.Exec(`UPDATE episode SET ep_intento=? WHERE ep_meta=0 AND season_id=(SELECT id FROM season WHERE title_id=? AND number=?)`,
		ahora.Unix(), titleID, temporada)
	if err != nil {
		return fmt.Errorf("mark season %d of %d: %w", temporada, titleID, err)
	}
	return nil
}

// GuardarReparto stores the cast and marks the title's extras as requested.
func (s *Store) GuardarReparto(titleID int64, reparto []Actor, ahora time.Time) error {
	b, err := json.Marshal(reparto)
	if err != nil {
		return fmt.Errorf("encode cast: %w", err)
	}
	_, err = s.db.Exec(`UPDATE title SET meta_reparto=?, meta_extra_ok=1, meta_extra_intento=? WHERE id=?`, string(b), ahora.Unix(), titleID)
	if err != nil {
		return fmt.Errorf("save cast of %d: %w", titleID, err)
	}
	return nil
}

// MarcarExtraIntentado records a failed attempt to request the extras (repeated after 7 days).
func (s *Store) MarcarExtraIntentado(titleID int64, ahora time.Time) error {
	if _, err := s.db.Exec(`UPDATE title SET meta_extra_intento=? WHERE id=?`, ahora.Unix(), titleID); err != nil {
		return fmt.Errorf("mark extras attempt of %d: %w", titleID, err)
	}
	return nil
}

// leerReparto decodes the stored JSON; an empty or corrupt value yields an empty cast.
func leerReparto(js string) []Actor {
	var r []Actor
	if js != "" {
		_ = json.Unmarshal([]byte(js), &r)
	}
	return r
}

// EpisodiosMeta returns the TMDB data of the episodes of a show that have it.
func (s *Store) EpisodiosMeta(titleID int64) (map[ClaveEp]EpisodioMeta, error) {
	filas, err := s.db.Query(`SELECT s.number, e.number, e.ep_titulo, e.ep_desc, e.ep_fecha, e.ep_minutos, e.ep_still
		FROM episode e JOIN season s ON s.id=e.season_id WHERE s.title_id=? AND e.ep_meta=1`, titleID)
	if err != nil {
		return nil, fmt.Errorf("read episode data of %d: %w", titleID, err)
	}
	defer filas.Close()
	res := map[ClaveEp]EpisodioMeta{}
	for filas.Next() {
		var k ClaveEp
		var m EpisodioMeta
		var still int
		if err := filas.Scan(&k.Temporada, &k.Numero, &m.Titulo, &m.Descripcion, &m.Fecha, &m.Minutos, &still); err != nil {
			return nil, fmt.Errorf("read episode data: %w", err)
		}
		m.Miniatura = still == 1
		res[k] = m
	}
	return res, filas.Err()
}
