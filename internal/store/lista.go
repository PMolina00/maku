package store

import (
	"fmt"
	"time"
)

// AlternarLista adds the title to the profile's "My list" or removes it; it returns true if it ended up in the list.
func (s *Store) AlternarLista(perfil, titleID int64) (bool, error) {
	en, err := s.EnLista(perfil, titleID)
	if err != nil {
		return false, err
	}
	return !en, s.FijarLista(perfil, titleID, !en)
}

// FijarLista adds (en=true) or removes the title from the profile's "My list".
func (s *Store) FijarLista(perfil, titleID int64, en bool) error {
	var err error
	if en {
		_, err = s.db.Exec(`INSERT OR IGNORE INTO mi_lista(profile_id, title_id, alta) VALUES(?, ?, ?)`, perfil, titleID, time.Now().UnixNano())
	} else {
		_, err = s.db.Exec(`DELETE FROM mi_lista WHERE profile_id=? AND title_id=?`, perfil, titleID)
	}
	if err != nil {
		return fmt.Errorf("update My list for title %d (profile %d): %w", titleID, perfil, err)
	}
	return nil
}

// EnLista reports whether the title is in the profile's "My list".
func (s *Store) EnLista(perfil, titleID int64) (bool, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM mi_lista WHERE profile_id=? AND title_id=?`, perfil, titleID).Scan(&n); err != nil {
		return false, fmt.Errorf("read My list for title %d (profile %d): %w", titleID, perfil, err)
	}
	return n > 0, nil
}

// IDsLista returns the titles saved by the profile, most recent first.
func (s *Store) IDsLista(perfil int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT title_id FROM mi_lista WHERE profile_id=? ORDER BY alta DESC`, perfil)
	if err != nil {
		return nil, fmt.Errorf("list My list (profile %d): %w", perfil, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("read My list: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
