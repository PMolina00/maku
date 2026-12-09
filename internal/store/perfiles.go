package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// maxPerfiles is the maximum number of profiles per account.
const maxPerfiles = 6

// ErrDemasiadosPerfiles means the account already has the maximum number of profiles.
var ErrDemasiadosPerfiles = errors.New("account already has the maximum number of profiles")

// ErrUltimoPerfil means the account's only profile cannot be deleted.
var ErrUltimoPerfil = errors.New("cannot delete the last profile of the account")

// ErrNombrePerfilRepetido means another profile of the account already uses that name.
var ErrNombrePerfilRepetido = errors.New("profile name already exists in the account")

// Perfil is a profile of an account.
type Perfil struct {
	ID, CuentaID  int64
	Nombre, Color string
}

// validarNombrePerfil rejects empty names or names already used in the account, except by profile excluir.
func validarNombrePerfil(tx *sql.Tx, cuentaID, excluir int64, nombre string) error {
	if strings.TrimSpace(nombre) == "" {
		return errors.New("profile name cannot be empty")
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ? AND name = ? AND id <> ?`,
		cuentaID, nombre, excluir).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: %q", ErrNombrePerfilRepetido, nombre)
	}
	return nil
}

// CrearPerfil inserts a profile into the account, in one transaction, enforcing the maximum and unique names.
func (s *Store) CrearPerfil(cuentaID int64, nombre, color string) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("create profile: %w", err)
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ?`, cuentaID).Scan(&n); err != nil {
		return 0, fmt.Errorf("create profile: %w", err)
	}
	if n >= maxPerfiles {
		return 0, fmt.Errorf("create profile: %w", ErrDemasiadosPerfiles)
	}
	if err := validarNombrePerfil(tx, cuentaID, 0, nombre); err != nil {
		return 0, fmt.Errorf("create profile: %w", err)
	}
	res, err := tx.Exec(`INSERT INTO profile(name, color, cuenta_id) VALUES (?, ?, ?)`, nombre, color, cuentaID)
	if err != nil {
		return 0, fmt.Errorf("create profile: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create profile: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("create profile: %w", err)
	}
	return id, nil
}

const columnasPerfil = `id, cuenta_id, name, COALESCE(color, '')`

// PerfilesDe returns the account's profiles ordered by id.
func (s *Store) PerfilesDe(cuentaID int64) ([]Perfil, error) {
	rows, err := s.db.Query(`SELECT `+columnasPerfil+` FROM profile WHERE cuenta_id = ? ORDER BY id`, cuentaID)
	if err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	defer rows.Close()
	var out []Perfil
	for rows.Next() {
		var p Perfil
		if err := rows.Scan(&p.ID, &p.CuentaID, &p.Nombre, &p.Color); err != nil {
			return nil, fmt.Errorf("list profiles: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list profiles: %w", err)
	}
	return out, nil
}

// PerfilDe finds a profile by id; it returns false if it does not exist.
func (s *Store) PerfilDe(id int64) (Perfil, bool, error) {
	var p Perfil
	err := s.db.QueryRow(`SELECT `+columnasPerfil+` FROM profile WHERE id = ? AND cuenta_id IS NOT NULL`, id).
		Scan(&p.ID, &p.CuentaID, &p.Nombre, &p.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return Perfil{}, false, nil
	}
	if err != nil {
		return Perfil{}, false, fmt.Errorf("find profile: %w", err)
	}
	return p, true, nil
}

// EditarPerfil changes the profile's name and color; it fails if it does not exist or the name is invalid.
func (s *Store) EditarPerfil(id int64, nombre, color string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("edit profile: %w", err)
	}
	defer tx.Rollback()

	var cuentaID int64
	err = tx.QueryRow(`SELECT cuenta_id FROM profile WHERE id = ? AND cuenta_id IS NOT NULL`, id).Scan(&cuentaID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("edit profile %d: does not exist", id)
	}
	if err != nil {
		return fmt.Errorf("edit profile: %w", err)
	}
	if err := validarNombrePerfil(tx, cuentaID, id, nombre); err != nil {
		return fmt.Errorf("edit profile: %w", err)
	}
	if _, err := tx.Exec(`UPDATE profile SET name = ?, color = ? WHERE id = ?`, nombre, color, id); err != nil {
		return fmt.Errorf("edit profile: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("edit profile: %w", err)
	}
	return nil
}

// BorrarPerfil deletes the profile and its progress, unless it is the account's last one (ErrUltimoPerfil).
// Progress is deleted explicitly so it does not depend on ON DELETE CASCADE.
func (s *Store) BorrarPerfil(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	defer tx.Rollback()

	var cuentaID int64
	err = tx.QueryRow(`SELECT cuenta_id FROM profile WHERE id = ? AND cuenta_id IS NOT NULL`, id).Scan(&cuentaID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("delete profile %d: does not exist", id)
	}
	if err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ?`, cuentaID).Scan(&n); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	if n <= 1 {
		return fmt.Errorf("delete profile %d: %w", id, ErrUltimoPerfil)
	}
	if _, err := tx.Exec(`DELETE FROM progress WHERE profile_id = ?`, id); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM profile WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("delete profile: %w", err)
	}
	return nil
}
