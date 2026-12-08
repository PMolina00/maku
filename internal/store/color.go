package store

import "fmt"

// ColorNinguno marca un póster sin color utilizable (para no recalcularlo en cada pasada).
const ColorNinguno = "-"

// TitulosSinColor devuelve los títulos con póster descargado cuyo color aún no se calculó.
func (s *Store) TitulosSinColor() ([]int64, error) {
	rows, err := s.db.Query(`SELECT id FROM title WHERE meta_imgs=1 AND meta_color='' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("listar títulos sin color: %w", err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("leer título sin color: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// GuardarColor guarda el color dominante del título ("#rrggbb" o ColorNinguno).
func (s *Store) GuardarColor(titleID int64, color string) error {
	if _, err := s.db.Exec(`UPDATE title SET meta_color=? WHERE id=?`, color, titleID); err != nil {
		return fmt.Errorf("guardar color del título %d: %w", titleID, err)
	}
	return nil
}
