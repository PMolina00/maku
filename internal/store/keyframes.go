package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// GuardarKeyframes guarda (o reemplaza) el índice de keyframes codificado de un file.
func (s *Store) GuardarKeyframes(fileID int64, blob []byte) error {
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO keyframes(file_id, blob) VALUES (?,?)`, fileID, blob); err != nil {
		return fmt.Errorf("guardar keyframes del file %d: %w", fileID, err)
	}
	return nil
}

// ObtenerKeyframes devuelve el índice de keyframes del file; false si no hay.
func (s *Store) ObtenerKeyframes(fileID int64) ([]byte, bool, error) {
	var b []byte
	err := s.db.QueryRow(`SELECT blob FROM keyframes WHERE file_id=?`, fileID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("leer keyframes del file %d: %w", fileID, err)
	}
	return b, true, nil
}
