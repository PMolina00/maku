package store

import (
	"fmt"
	"time"
)

// FilesSinPreparar returns the files with prepared_at NULL (id and path only), most recent (mtime) first.
func (s *Store) FilesSinPreparar() ([]File, error) {
	return s.filesPorPreparacion(`IS NULL`)
}

// FilesPreparados returns the already prepared files (id and path only), most recent (mtime) first.
func (s *Store) FilesPreparados() ([]File, error) {
	return s.filesPorPreparacion(`IS NOT NULL`)
}

func (s *Store) filesPorPreparacion(cond string) ([]File, error) {
	rows, err := s.db.Query(`SELECT id, path FROM file WHERE prepared_at ` + cond + ` ORDER BY mtime DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("list files (prepared_at %s): %w", cond, err)
	}
	defer rows.Close()
	var fs []File
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.Path); err != nil {
			return nil, fmt.Errorf("read unprepared file: %w", err)
		}
		fs = append(fs, f)
	}
	return fs, rows.Err()
}

// GuardarSondeo replaces the file's streams and sets duration, container and prepared_at, all in one transaction.
func (s *Store) GuardarSondeo(fileID int64, duracion float64, contenedor string, streams []Stream) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("save probe of file %d: %w", fileID, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM stream WHERE file_id=?`, fileID); err != nil {
		return fmt.Errorf("delete streams of file %d: %w", fileID, err)
	}
	for _, x := range streams {
		if _, err := tx.Exec(`INSERT INTO stream(file_id, idx, type, codec, profile, level, bit_depth, channels, lang, title, "default", forced, height) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			fileID, x.Idx, x.Type, x.Codec, x.Profile, x.Level, x.BitDepth, x.Channels, x.Lang, x.Title, x.Default, x.Forced, x.Height); err != nil {
			return fmt.Errorf("insert stream %d of file %d: %w", x.Idx, fileID, err)
		}
	}
	if _, err := tx.Exec(`UPDATE file SET duration=?, container=?, prepared_at=? WHERE id=?`,
		duracion, contenedor, time.Now().Unix(), fileID); err != nil {
		return fmt.Errorf("update file %d: %w", fileID, err)
	}
	return tx.Commit()
}

// StreamsDeFile returns the file's streams ordered by idx.
func (s *Store) StreamsDeFile(fileID int64) ([]Stream, error) {
	rows, err := s.db.Query(`SELECT id FROM stream WHERE file_id=? ORDER BY idx`, fileID)
	if err != nil {
		return nil, fmt.Errorf("list streams of file %d: %w", fileID, err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("read stream: %w", err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []Stream
	for _, id := range ids {
		x, err := s.ObtenerStream(id)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, nil
}
