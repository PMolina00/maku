package store

import (
	"fmt"
	"time"
)

// AlternarLista agrega el título a "Mi lista" del perfil o lo quita; devuelve true si quedó en la lista.
func (s *Store) AlternarLista(perfil, titleID int64) (bool, error) {
	en, err := s.EnLista(perfil, titleID)
	if err != nil {
		return false, err
	}
	return !en, s.FijarLista(perfil, titleID, !en)
}

// FijarLista agrega (en=true) o quita el título de "Mi lista" del perfil.
func (s *Store) FijarLista(perfil, titleID int64, en bool) error {
	var err error
	if en {
		_, err = s.db.Exec(`INSERT OR IGNORE INTO mi_lista(profile_id, title_id, alta) VALUES(?, ?, ?)`, perfil, titleID, time.Now().UnixNano())
	} else {
		_, err = s.db.Exec(`DELETE FROM mi_lista WHERE profile_id=? AND title_id=?`, perfil, titleID)
	}
	if err != nil {
		return fmt.Errorf("actualizar Mi lista del título %d (perfil %d): %w", titleID, perfil, err)
	}
	return nil
}

// EnLista dice si el título está en "Mi lista" del perfil.
func (s *Store) EnLista(perfil, titleID int64) (bool, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM mi_lista WHERE profile_id=? AND title_id=?`, perfil, titleID).Scan(&n); err != nil {
		return false, fmt.Errorf("leer Mi lista del título %d (perfil %d): %w", titleID, perfil, err)
	}
	return n > 0, nil
}

// IDsLista devuelve los títulos guardados por el perfil, el más reciente primero.
func (s *Store) IDsLista(perfil int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT title_id FROM mi_lista WHERE profile_id=? ORDER BY alta DESC`, perfil)
	if err != nil {
		return nil, fmt.Errorf("listar Mi lista (perfil %d): %w", perfil, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("leer Mi lista: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
