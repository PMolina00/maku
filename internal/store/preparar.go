package store

import (
	"fmt"
	"time"
)

// FilesSinPreparar devuelve los files con prepared_at NULL (solo id y path), los más recientes (mtime) primero.
func (s *Store) FilesSinPreparar() ([]File, error) {
	return s.filesPorPreparacion(`IS NULL`)
}

// FilesPreparados devuelve los files ya preparados (solo id y path), los más recientes (mtime) primero.
func (s *Store) FilesPreparados() ([]File, error) {
	return s.filesPorPreparacion(`IS NOT NULL`)
}

func (s *Store) filesPorPreparacion(cond string) ([]File, error) {
	rows, err := s.db.Query(`SELECT id, path FROM file WHERE prepared_at ` + cond + ` ORDER BY mtime DESC, id`)
	if err != nil {
		return nil, fmt.Errorf("listar files (prepared_at %s): %w", cond, err)
	}
	defer rows.Close()
	var fs []File
	for rows.Next() {
		var f File
		if err := rows.Scan(&f.ID, &f.Path); err != nil {
			return nil, fmt.Errorf("leer file sin preparar: %w", err)
		}
		fs = append(fs, f)
	}
	return fs, rows.Err()
}

// GuardarSondeo reemplaza los streams del file y fija duration, container y prepared_at, todo en una transacción.
func (s *Store) GuardarSondeo(fileID int64, duracion float64, contenedor string, streams []Stream) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("guardar sondeo del file %d: %w", fileID, err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM stream WHERE file_id=?`, fileID); err != nil {
		return fmt.Errorf("borrar streams del file %d: %w", fileID, err)
	}
	for _, x := range streams {
		if _, err := tx.Exec(`INSERT INTO stream(file_id, idx, type, codec, profile, level, bit_depth, channels, lang, title, "default", forced, height) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			fileID, x.Idx, x.Type, x.Codec, x.Profile, x.Level, x.BitDepth, x.Channels, x.Lang, x.Title, x.Default, x.Forced, x.Height); err != nil {
			return fmt.Errorf("insertar stream %d del file %d: %w", x.Idx, fileID, err)
		}
	}
	if _, err := tx.Exec(`UPDATE file SET duration=?, container=?, prepared_at=? WHERE id=?`,
		duracion, contenedor, time.Now().Unix(), fileID); err != nil {
		return fmt.Errorf("actualizar file %d: %w", fileID, err)
	}
	return tx.Commit()
}

// StreamsDeFile devuelve los streams del file ordenados por idx.
func (s *Store) StreamsDeFile(fileID int64) ([]Stream, error) {
	rows, err := s.db.Query(`SELECT id FROM stream WHERE file_id=? ORDER BY idx`, fileID)
	if err != nil {
		return nil, fmt.Errorf("listar streams del file %d: %w", fileID, err)
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("leer stream: %w", err)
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
