package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// asegurar devuelve el id de la fila que cumple sel, o la inserta con ins si no existe.
func (s *Store) asegurar(sel, ins string, args ...any) (int64, error) {
	var id int64
	err := s.db.QueryRow(sel, args...).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	return s.insertar(ins, args...)
}

// AsegurarLibrary busca la library por su raíz o la crea con ese tipo.
func (s *Store) AsegurarLibrary(root, kind string) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM library WHERE root=?`, `INSERT INTO library(root, kind) VALUES (?,?)`, root, kind)
	if err != nil {
		return 0, fmt.Errorf("asegurar library %q: %w", root, err)
	}
	return id, nil
}

// AsegurarTitle busca el título por (library, tipo, nombre, año) o lo crea.
func (s *Store) AsegurarTitle(libraryID int64, kind, name string, year int) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM title WHERE library_id=? AND kind=? AND name=? AND year=?`,
		`INSERT INTO title(library_id, kind, name, year) VALUES (?,?,?,?)`, libraryID, kind, name, year)
	if err != nil {
		return 0, fmt.Errorf("asegurar title %q: %w", name, err)
	}
	return id, nil
}

// AsegurarTitleSinClasificar crea (o reutiliza) un título película "sin clasificar" con el
// nombre del archivo. Si ya hay otro con ese nombre se usa "padre/nombre" para que coexistan.
// El año -1 evita chocar con las películas normales en la clave única.
func (s *Store) AsegurarTitleSinClasificar(libraryID int64, nombre, padre string) (int64, error) {
	var existe int64
	err := s.db.QueryRow(`SELECT id FROM title WHERE library_id=? AND sin_clasificar=1 AND name=?`, libraryID, nombre).Scan(&existe)
	if err == nil && padre != "" {
		nombre = padre + "/" + nombre
	}
	id, err := s.asegurar(`SELECT id FROM title WHERE library_id=? AND kind=? AND name=? AND year=?`,
		`INSERT INTO title(library_id, kind, name, year, sin_clasificar) VALUES (?,?,?,?,1)`, libraryID, "movie", nombre, -1)
	if err != nil {
		return 0, fmt.Errorf("asegurar title sin clasificar %q: %w", nombre, err)
	}
	return id, nil
}

// FileSinClasificar indica si el file pertenece a un título sin clasificar.
func (s *Store) FileSinClasificar(fileID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM file f JOIN title t ON t.id=f.title_id
		WHERE f.id=? AND t.sin_clasificar=1`, fileID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("consultar file %d: %w", fileID, err)
	}
	return n > 0, nil
}

// AsegurarSeason busca la temporada (title, número) o la crea.
func (s *Store) AsegurarSeason(titleID, number int64) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM season WHERE title_id=? AND number=?`,
		`INSERT INTO season(title_id, number) VALUES (?,?)`, titleID, number)
	if err != nil {
		return 0, fmt.Errorf("asegurar season %d: %w", number, err)
	}
	return id, nil
}

// AsegurarEpisode busca el episodio (season, número) o lo crea.
func (s *Store) AsegurarEpisode(seasonID, number int64) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM episode WHERE season_id=? AND number=?`,
		`INSERT INTO episode(season_id, number) VALUES (?,?)`, seasonID, number)
	if err != nil {
		return 0, fmt.Errorf("asegurar episode %d: %w", number, err)
	}
	return id, nil
}

// FilePorPath devuelve el file con esa ruta; ok es false si no existe.
func (s *Store) FilePorPath(path string) (f File, ok bool, err error) {
	var id int64
	err = s.db.QueryRow(`SELECT id FROM file WHERE path=?`, path).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return f, false, nil
	}
	if err != nil {
		return f, false, fmt.Errorf("buscar file %q: %w", path, err)
	}
	f, err = s.ObtenerFile(id)
	return f, err == nil, err
}

// ActualizarFile fija size y mtime, marca el file como no preparado y borra sus streams.
func (s *Store) ActualizarFile(id, size, mtime int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("actualizar file %d: %w", id, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE file SET size=?, mtime=?, prepared_at=NULL WHERE id=?`, size, mtime, id); err != nil {
		return fmt.Errorf("actualizar file %d: %w", id, err)
	}
	if _, err := tx.Exec(`DELETE FROM stream WHERE file_id=?`, id); err != nil {
		return fmt.Errorf("borrar streams del file %d: %w", id, err)
	}
	if _, err := tx.Exec(`DELETE FROM keyframes WHERE file_id=?`, id); err != nil {
		return fmt.Errorf("borrar keyframes del file %d: %w", id, err)
	}
	return tx.Commit()
}

// RutasDeLibrary devuelve id->ruta de los files de la library (películas y episodios).
func (s *Store) RutasDeLibrary(libraryID int64) (map[int64]string, error) {
	rows, err := s.db.Query(`SELECT f.id, f.path FROM file f
		LEFT JOIN episode e ON e.id=f.episode_id LEFT JOIN season se ON se.id=e.season_id
		JOIN title t ON t.id=COALESCE(f.title_id, se.title_id) WHERE t.library_id=?`, libraryID)
	if err != nil {
		return nil, fmt.Errorf("listar files de la library %d: %w", libraryID, err)
	}
	defer rows.Close()
	m := map[int64]string{}
	for rows.Next() {
		var id int64
		var p string
		if err := rows.Scan(&id, &p); err != nil {
			return nil, fmt.Errorf("leer file: %w", err)
		}
		m[id] = p
	}
	return m, rows.Err()
}

// BorrarHuerfanos elimina episodios sin file, temporadas sin episodios y títulos sin files ni temporadas.
func (s *Store) BorrarHuerfanos() error {
	for _, q := range []string{
		`DELETE FROM episode WHERE id NOT IN (SELECT episode_id FROM file WHERE episode_id IS NOT NULL)`,
		`DELETE FROM season WHERE id NOT IN (SELECT season_id FROM episode)`,
		`DELETE FROM title WHERE id NOT IN (SELECT title_id FROM file WHERE title_id IS NOT NULL)
			AND id NOT IN (SELECT title_id FROM season)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("borrar huérfanos: %w", err)
		}
	}
	return nil
}

// Contar devuelve el número de filas de una tabla (nombre fijo, nunca de entrada externa).
func (s *Store) Contar(tabla string) (int, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + tabla).Scan(&n); err != nil {
		return 0, fmt.Errorf("contar %s: %w", tabla, err)
	}
	return n, nil
}
