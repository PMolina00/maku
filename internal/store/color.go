package store

import "fmt"

// ColorNinguno marks a poster with no usable color (so it is not recomputed on every pass).
const ColorNinguno = "-"

// TitulosSinColor returns titles with a downloaded poster whose color has not been computed yet.
func (s *Store) TitulosSinColor() ([]int64, error) {
	rows, err := s.db.Query(`SELECT id FROM title WHERE meta_imgs=1 AND meta_color='' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("list titles without color: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read title without color: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GuardarColor stores the title's dominant color ("#rrggbb" or ColorNinguno).
func (s *Store) GuardarColor(titleID int64, color string) error {
	if _, err := s.db.Exec(`UPDATE title SET meta_color=? WHERE id=?`, color, titleID); err != nil {
		return fmt.Errorf("save color of title %d: %w", titleID, err)
	}
	return nil
}
