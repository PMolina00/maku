package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// GuardarKeyframes stores (or replaces) the encoded keyframe index of a file.
func (s *Store) GuardarKeyframes(fileID int64, blob []byte) error {
	if _, err := s.db.Exec(`INSERT OR REPLACE INTO keyframes(file_id, blob) VALUES (?,?)`, fileID, blob); err != nil {
		return fmt.Errorf("save keyframes of file %d: %w", fileID, err)
	}
	return nil
}

// ObtenerKeyframes returns the file's keyframe index; false if there is none.
func (s *Store) ObtenerKeyframes(fileID int64) ([]byte, bool, error) {
	var b []byte
	err := s.db.QueryRow(`SELECT blob FROM keyframes WHERE file_id=?`, fileID).Scan(&b)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read keyframes of file %d: %w", fileID, err)
	}
	return b, true, nil
}
