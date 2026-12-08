package store

import (
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Continuar es un archivo empezado y no terminado, con lo necesario para pintarlo.
type Continuar struct {
	FileID, TitleID     int64
	Titulo              string
	Temporada, Episodio int64 // 0 en películas
	Posicion, Duracion  float64
}

// Progreso es la posición guardada de un archivo.
type Progreso struct {
	Posicion, Duracion float64
	Visto              bool
}

// EsVisto indica si una posición cuenta como terminado: al menos el 90 % o quedan menos de 60 s.
func EsVisto(posicion, duracion float64) bool {
	return duracion > 0 && (posicion >= 0.9*duracion || duracion-posicion < 60)
}

// GuardarProgreso registra (o actualiza) la posición de un archivo en un perfil.
func (s *Store) GuardarProgreso(perfil, fileID int64, posicion, duracion float64) error {
	visto := 0
	if EsVisto(posicion, duracion) {
		visto = 1
	}
	_, err := s.db.Exec(`INSERT INTO progress(profile_id, file_id, position, duration, watched, updated_at) VALUES (?,?,?,?,?,?)
		ON CONFLICT(profile_id, file_id) DO UPDATE SET position=excluded.position, duration=excluded.duration,
		watched=excluded.watched, updated_at=excluded.updated_at`,
		perfil, fileID, posicion, duracion, visto, time.Now().UnixNano())
	if err != nil {
		return fmt.Errorf("guardar progreso de %d: %w", fileID, err)
	}
	return nil
}

// ProgresoDe devuelve la posición guardada de un archivo; ok es false si no hay progreso.
func (s *Store) ProgresoDe(perfil, fileID int64) (posicion float64, visto, ok bool, err error) {
	var v int
	e := s.db.QueryRow(`SELECT position, watched FROM progress WHERE profile_id=? AND file_id=?`, perfil, fileID).Scan(&posicion, &v)
	if e != nil {
		if errors.Is(e, sql.ErrNoRows) {
			return 0, false, false, nil
		}
		return 0, false, false, fmt.Errorf("leer progreso de %d: %w", fileID, e)
	}
	return posicion, v == 1, true, nil
}

// ContinuarViendo lista los archivos empezados (más de 10 s) y no vistos, los más recientes primero.
func (s *Store) ContinuarViendo(perfil int64, limite int) ([]Continuar, error) {
	rows, err := s.db.Query(`SELECT p.file_id, p.position, p.duration, COALESCE(t.id, t2.id), COALESCE(NULLIF(t.meta_titulo, ''), t.name, NULLIF(t2.meta_titulo, ''), t2.name),
		COALESCE(s.number,0), COALESCE(e.number,0)
		FROM progress p JOIN file f ON f.id=p.file_id
		LEFT JOIN title t ON t.id=f.title_id
		LEFT JOIN episode e ON e.id=f.episode_id LEFT JOIN season s ON s.id=e.season_id
		LEFT JOIN title t2 ON t2.id=s.title_id
		WHERE p.profile_id=? AND p.watched=0 AND p.position>10
		ORDER BY p.updated_at DESC LIMIT ?`, perfil, limite)
	if err != nil {
		return nil, fmt.Errorf("continuar viendo: %w", err)
	}
	defer rows.Close()
	var out []Continuar
	for rows.Next() {
		var c Continuar
		if err := rows.Scan(&c.FileID, &c.Posicion, &c.Duracion, &c.TitleID, &c.Titulo, &c.Temporada, &c.Episodio); err != nil {
			return nil, fmt.Errorf("continuar viendo: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ProgresosDeTitle devuelve el progreso por file de un título (películas y episodios).
func (s *Store) ProgresosDeTitle(perfil, titleID int64) (map[int64]Progreso, error) {
	rows, err := s.db.Query(`SELECT p.file_id, p.position, p.duration, p.watched FROM progress p JOIN file f ON f.id=p.file_id
		LEFT JOIN episode e ON e.id=f.episode_id LEFT JOIN season s ON s.id=e.season_id
		WHERE p.profile_id=? AND (f.title_id=? OR s.title_id=?)`, perfil, titleID, titleID)
	if err != nil {
		return nil, fmt.Errorf("progresos de %d: %w", titleID, err)
	}
	defer rows.Close()
	out := map[int64]Progreso{}
	for rows.Next() {
		var id int64
		var p Progreso
		var v int
		if err := rows.Scan(&id, &p.Posicion, &p.Duracion, &v); err != nil {
			return nil, fmt.Errorf("progresos de %d: %w", titleID, err)
		}
		p.Visto = v == 1
		out[id] = p
	}
	return out, rows.Err()
}

// SiguienteArchivo devuelve el file del episodio siguiente (orden temporada/episodio) del mismo título.
func (s *Store) SiguienteArchivo(fileID int64) (int64, bool, error) {
	var ep int64
	if err := s.db.QueryRow(`SELECT COALESCE(episode_id,0) FROM file WHERE id=?`, fileID).Scan(&ep); err != nil || ep == 0 {
		return 0, false, nil
	}
	var id int64
	err := s.db.QueryRow(`SELECT MIN(f.id) FROM episode e JOIN season s ON s.id=e.season_id JOIN file f ON f.episode_id=e.id
		JOIN season s0 ON s0.title_id=s.title_id JOIN episode e0 ON e0.season_id=s0.id
		WHERE e0.id=? AND (s.number>s0.number OR (s.number=s0.number AND e.number>e0.number))
		GROUP BY e.id ORDER BY s.number, e.number LIMIT 1`, ep).Scan(&id)
	if err != nil {
		return 0, false, nil
	}
	return id, true, nil
}
