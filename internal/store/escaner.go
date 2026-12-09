package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// asegurar returns the id of the row matching sel, or inserts it with ins if missing.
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

// AsegurarLibrary finds the library by its root or creates it with that kind.
func (s *Store) AsegurarLibrary(root, kind string) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM library WHERE root=?`, `INSERT INTO library(root, kind) VALUES (?,?)`, root, kind)
	if err != nil {
		return 0, fmt.Errorf("ensure library %q: %w", root, err)
	}
	return id, nil
}

// AsegurarTitle finds the title by (library, kind, name, year) or creates it.
func (s *Store) AsegurarTitle(libraryID int64, kind, name string, year int) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM title WHERE library_id=? AND kind=? AND name=? AND year=?`,
		`INSERT INTO title(library_id, kind, name, year) VALUES (?,?,?,?)`, libraryID, kind, name, year)
	if err != nil {
		return 0, fmt.Errorf("ensure title %q: %w", name, err)
	}
	return id, nil
}

// AsegurarTitleSinClasificar creates (or reuses) an "unclassified" movie title named after
// the file. If another one already has that name, "parent/name" is used so both can coexist.
// Year -1 avoids clashing with regular movies on the unique key.
func (s *Store) AsegurarTitleSinClasificar(libraryID int64, nombre, padre string) (int64, error) {
	var existe int64
	err := s.db.QueryRow(`SELECT id FROM title WHERE library_id=? AND sin_clasificar=1 AND name=?`, libraryID, nombre).Scan(&existe)
	if err == nil && padre != "" {
		nombre = padre + "/" + nombre
	}
	id, err := s.asegurar(`SELECT id FROM title WHERE library_id=? AND kind=? AND name=? AND year=?`,
		`INSERT INTO title(library_id, kind, name, year, sin_clasificar) VALUES (?,?,?,?,1)`, libraryID, "movie", nombre, -1)
	if err != nil {
		return 0, fmt.Errorf("ensure unclassified title %q: %w", nombre, err)
	}
	return id, nil
}

// FileSinClasificar reports whether the file belongs to an unclassified title.
func (s *Store) FileSinClasificar(fileID int64) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM file f JOIN title t ON t.id=f.title_id
		WHERE f.id=? AND t.sin_clasificar=1`, fileID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("query file %d: %w", fileID, err)
	}
	return n > 0, nil
}

// AsegurarSeason finds the season (title, number) or creates it.
func (s *Store) AsegurarSeason(titleID, number int64) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM season WHERE title_id=? AND number=?`,
		`INSERT INTO season(title_id, number) VALUES (?,?)`, titleID, number)
	if err != nil {
		return 0, fmt.Errorf("ensure season %d: %w", number, err)
	}
	return id, nil
}

// AsegurarEpisode finds the episode (season, number) or creates it.
func (s *Store) AsegurarEpisode(seasonID, number int64) (int64, error) {
	id, err := s.asegurar(`SELECT id FROM episode WHERE season_id=? AND number=?`,
		`INSERT INTO episode(season_id, number) VALUES (?,?)`, seasonID, number)
	if err != nil {
		return 0, fmt.Errorf("ensure episode %d: %w", number, err)
	}
	return id, nil
}

// FilePorPath returns the file with that path; ok is false if it does not exist.
func (s *Store) FilePorPath(path string) (f File, ok bool, err error) {
	var id int64
	err = s.db.QueryRow(`SELECT id FROM file WHERE path=?`, path).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return f, false, nil
	}
	if err != nil {
		return f, false, fmt.Errorf("find file %q: %w", path, err)
	}
	f, err = s.ObtenerFile(id)
	return f, err == nil, err
}

// ActualizarFile sets size and mtime, marks the file as not prepared and deletes its streams.
func (s *Store) ActualizarFile(id, size, mtime int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("update file %d: %w", id, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`UPDATE file SET size=?, mtime=?, prepared_at=NULL WHERE id=?`, size, mtime, id); err != nil {
		return fmt.Errorf("update file %d: %w", id, err)
	}
	if _, err := tx.Exec(`DELETE FROM stream WHERE file_id=?`, id); err != nil {
		return fmt.Errorf("delete streams of file %d: %w", id, err)
	}
	if _, err := tx.Exec(`DELETE FROM keyframes WHERE file_id=?`, id); err != nil {
		return fmt.Errorf("delete keyframes of file %d: %w", id, err)
	}
	return tx.Commit()
}

// RutasDeLibrary returns id->path for the library's files (movies and episodes).
func (s *Store) RutasDeLibrary(libraryID int64) (map[int64]string, error) {
	rows, err := s.db.Query(`SELECT f.id, f.path FROM file f
		LEFT JOIN episode e ON e.id=f.episode_id LEFT JOIN season se ON se.id=e.season_id
		JOIN title t ON t.id=COALESCE(f.title_id, se.title_id) WHERE t.library_id=?`, libraryID)
	if err != nil {
		return nil, fmt.Errorf("list files of library %d: %w", libraryID, err)
	}
	defer rows.Close()
	m := map[int64]string{}
	for rows.Next() {
		var id int64
		var p string
		if err := rows.Scan(&id, &p); err != nil {
			return nil, fmt.Errorf("read file: %w", err)
		}
		m[id] = p
	}
	return m, rows.Err()
}

// BorrarHuerfanos removes episodes without a file, seasons without episodes, and titles without files or seasons.
func (s *Store) BorrarHuerfanos() error {
	for _, q := range []string{
		`DELETE FROM episode WHERE id NOT IN (SELECT episode_id FROM file WHERE episode_id IS NOT NULL)`,
		`DELETE FROM season WHERE id NOT IN (SELECT season_id FROM episode)`,
		`DELETE FROM title WHERE id NOT IN (SELECT title_id FROM file WHERE title_id IS NOT NULL)
			AND id NOT IN (SELECT title_id FROM season)`,
	} {
		if _, err := s.db.Exec(q); err != nil {
			return fmt.Errorf("delete orphans: %w", err)
		}
	}
	return nil
}

// Contar returns the number of rows in a table (fixed name, never from external input).
func (s *Store) Contar(tabla string) (int, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM ` + tabla).Scan(&n); err != nil {
		return 0, fmt.Errorf("count %s: %w", tabla, err)
	}
	return n, nil
}
