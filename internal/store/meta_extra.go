package store

import (
	"encoding/json"
	"fmt"
	"time"
)

// Actor es un intérprete del reparto de un título.
type Actor struct {
	Nombre    string `json:"n"`
	Personaje string `json:"p"`
}

// EpisodioMeta son los datos de TMDB de un episodio. Miniatura indica que ep/<T>x<E>.jpg está en disco.
type EpisodioMeta struct {
	Titulo, Descripcion, Fecha string
	Minutos                    int
	Miniatura                  bool
}

// ClaveEp identifica un episodio por temporada y número.
type ClaveEp struct{ Temporada, Numero int64 }

// TitulosConExtras devuelve los títulos identificados a los que faltan reparto (reintento cada 7 días)
// o datos de episodios (series con episodios nunca pedidos, o sin datos y pedidos hace más de 7 días).
func (s *Store) TitulosConExtras(ahora time.Time) ([]Title, error) {
	lim := ahora.Add(-reintentoNoEncontr).Unix()
	filas, err := s.db.Query(`SELECT id, kind, name FROM title
		WHERE sin_clasificar=0 AND meta_estado=1 AND tmdb_id IS NOT NULL AND (
		  (meta_extra_ok=0 AND meta_extra_intento<?) OR
		  (kind='show' AND EXISTS (SELECT 1 FROM episode e JOIN season s ON s.id=e.season_id
		     WHERE s.title_id=title.id AND (e.ep_intento=0 OR (e.ep_meta=0 AND e.ep_intento<?)))))
		ORDER BY id`, lim, lim)
	if err != nil {
		return nil, fmt.Errorf("consultar títulos con datos pendientes: %w", err)
	}
	defer filas.Close()
	var res []Title
	for filas.Next() {
		var t Title
		if err := filas.Scan(&t.ID, &t.Kind, &t.Name); err != nil {
			return nil, fmt.Errorf("leer título con datos pendientes: %w", err)
		}
		res = append(res, t)
	}
	return res, filas.Err()
}

// TemporadasPendientes lista los números de temporada con episodios por pedir a TMDB.
func (s *Store) TemporadasPendientes(titleID int64, ahora time.Time) ([]int64, error) {
	filas, err := s.db.Query(`SELECT DISTINCT s.number FROM episode e JOIN season s ON s.id=e.season_id
		WHERE s.title_id=? AND (e.ep_intento=0 OR (e.ep_meta=0 AND e.ep_intento<?)) ORDER BY s.number`,
		titleID, ahora.Add(-reintentoNoEncontr).Unix())
	if err != nil {
		return nil, fmt.Errorf("temporadas pendientes de %d: %w", titleID, err)
	}
	defer filas.Close()
	var res []int64
	for filas.Next() {
		var n int64
		if err := filas.Scan(&n); err != nil {
			return nil, fmt.Errorf("leer temporada pendiente: %w", err)
		}
		res = append(res, n)
	}
	return res, filas.Err()
}

// GuardarEpisodio guarda los datos de TMDB del episodio (si existe en la biblioteca).
func (s *Store) GuardarEpisodio(titleID, temporada, numero int64, m EpisodioMeta, ahora time.Time) error {
	still := 0
	if m.Miniatura {
		still = 1
	}
	_, err := s.db.Exec(`UPDATE episode SET ep_meta=1, ep_intento=?, ep_titulo=?, ep_desc=?, ep_fecha=?, ep_minutos=?, ep_still=?
		WHERE number=? AND season_id=(SELECT id FROM season WHERE title_id=? AND number=?)`,
		ahora.Unix(), m.Titulo, m.Descripcion, m.Fecha, m.Minutos, still, numero, titleID, temporada)
	if err != nil {
		return fmt.Errorf("guardar episodio T%dE%d de %d: %w", temporada, numero, titleID, err)
	}
	return nil
}

// MarcarTemporadaIntentada registra la petición de la temporada en los episodios que siguen sin datos.
func (s *Store) MarcarTemporadaIntentada(titleID, temporada int64, ahora time.Time) error {
	_, err := s.db.Exec(`UPDATE episode SET ep_intento=? WHERE ep_meta=0 AND season_id=(SELECT id FROM season WHERE title_id=? AND number=?)`,
		ahora.Unix(), titleID, temporada)
	if err != nil {
		return fmt.Errorf("marcar temporada %d de %d: %w", temporada, titleID, err)
	}
	return nil
}

// GuardarReparto guarda el reparto y marca los extras del título como pedidos.
func (s *Store) GuardarReparto(titleID int64, reparto []Actor, ahora time.Time) error {
	b, err := json.Marshal(reparto)
	if err != nil {
		return fmt.Errorf("codificar reparto: %w", err)
	}
	_, err = s.db.Exec(`UPDATE title SET meta_reparto=?, meta_extra_ok=1, meta_extra_intento=? WHERE id=?`, string(b), ahora.Unix(), titleID)
	if err != nil {
		return fmt.Errorf("guardar reparto de %d: %w", titleID, err)
	}
	return nil
}

// MarcarExtraIntentado registra un intento fallido de pedir los extras (se repite pasados 7 días).
func (s *Store) MarcarExtraIntentado(titleID int64, ahora time.Time) error {
	if _, err := s.db.Exec(`UPDATE title SET meta_extra_intento=? WHERE id=?`, ahora.Unix(), titleID); err != nil {
		return fmt.Errorf("marcar intento de extras de %d: %w", titleID, err)
	}
	return nil
}

// leerReparto decodifica el JSON guardado; un valor vacío o dañado da reparto vacío.
func leerReparto(js string) []Actor {
	var r []Actor
	if js != "" {
		_ = json.Unmarshal([]byte(js), &r)
	}
	return r
}

// EpisodiosMeta devuelve los datos de TMDB de los episodios de una serie que los tienen.
func (s *Store) EpisodiosMeta(titleID int64) (map[ClaveEp]EpisodioMeta, error) {
	filas, err := s.db.Query(`SELECT s.number, e.number, e.ep_titulo, e.ep_desc, e.ep_fecha, e.ep_minutos, e.ep_still
		FROM episode e JOIN season s ON s.id=e.season_id WHERE s.title_id=? AND e.ep_meta=1`, titleID)
	if err != nil {
		return nil, fmt.Errorf("leer datos de episodios de %d: %w", titleID, err)
	}
	defer filas.Close()
	res := map[ClaveEp]EpisodioMeta{}
	for filas.Next() {
		var k ClaveEp
		var m EpisodioMeta
		var still int
		if err := filas.Scan(&k.Temporada, &k.Numero, &m.Titulo, &m.Descripcion, &m.Fecha, &m.Minutos, &still); err != nil {
			return nil, fmt.Errorf("leer datos de episodio: %w", err)
		}
		m.Miniatura = still == 1
		res[k] = m
	}
	return res, filas.Err()
}
