package store

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

// maxPerfiles es el número máximo de perfiles de una cuenta.
const maxPerfiles = 6

// ErrDemasiadosPerfiles indica que la cuenta ya tiene el máximo de perfiles.
var ErrDemasiadosPerfiles = errors.New("la cuenta ya tiene el máximo de perfiles")

// ErrUltimoPerfil indica que no se puede borrar el único perfil de la cuenta.
var ErrUltimoPerfil = errors.New("no se puede borrar el último perfil de la cuenta")

// Perfil es un perfil de una cuenta.
type Perfil struct {
	ID, CuentaID  int64
	Nombre, Color string
}

// validarNombrePerfil rechaza nombres vacíos o repetidos en la cuenta, salvo en el perfil excluir.
func validarNombrePerfil(tx *sql.Tx, cuentaID, excluir int64, nombre string) error {
	if strings.TrimSpace(nombre) == "" {
		return errors.New("el nombre del perfil no puede estar vacío")
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ? AND name = ? AND id <> ?`,
		cuentaID, nombre, excluir).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("el nombre %q ya existe en la cuenta", nombre)
	}
	return nil
}

// CrearPerfil inserta un perfil en la cuenta, en una transacción, respetando el máximo y los nombres.
func (s *Store) CrearPerfil(cuentaID int64, nombre, color string) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("crear perfil: %w", err)
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ?`, cuentaID).Scan(&n); err != nil {
		return 0, fmt.Errorf("crear perfil: %w", err)
	}
	if n >= maxPerfiles {
		return 0, fmt.Errorf("crear perfil: %w", ErrDemasiadosPerfiles)
	}
	if err := validarNombrePerfil(tx, cuentaID, 0, nombre); err != nil {
		return 0, fmt.Errorf("crear perfil: %w", err)
	}
	res, err := tx.Exec(`INSERT INTO profile(name, color, cuenta_id) VALUES (?, ?, ?)`, nombre, color, cuentaID)
	if err != nil {
		return 0, fmt.Errorf("crear perfil: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("crear perfil: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("crear perfil: %w", err)
	}
	return id, nil
}

const columnasPerfil = `id, cuenta_id, name, COALESCE(color, '')`

// PerfilesDe devuelve los perfiles de la cuenta ordenados por id.
func (s *Store) PerfilesDe(cuentaID int64) ([]Perfil, error) {
	rows, err := s.db.Query(`SELECT `+columnasPerfil+` FROM profile WHERE cuenta_id = ? ORDER BY id`, cuentaID)
	if err != nil {
		return nil, fmt.Errorf("listar perfiles: %w", err)
	}
	defer rows.Close()
	var out []Perfil
	for rows.Next() {
		var p Perfil
		if err := rows.Scan(&p.ID, &p.CuentaID, &p.Nombre, &p.Color); err != nil {
			return nil, fmt.Errorf("listar perfiles: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar perfiles: %w", err)
	}
	return out, nil
}

// PerfilDe busca un perfil por id; si no existe devuelve false.
func (s *Store) PerfilDe(id int64) (Perfil, bool, error) {
	var p Perfil
	err := s.db.QueryRow(`SELECT `+columnasPerfil+` FROM profile WHERE id = ? AND cuenta_id IS NOT NULL`, id).
		Scan(&p.ID, &p.CuentaID, &p.Nombre, &p.Color)
	if errors.Is(err, sql.ErrNoRows) {
		return Perfil{}, false, nil
	}
	if err != nil {
		return Perfil{}, false, fmt.Errorf("buscar perfil: %w", err)
	}
	return p, true, nil
}

// EditarPerfil cambia nombre y color del perfil; falla si no existe o el nombre no es válido.
func (s *Store) EditarPerfil(id int64, nombre, color string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("editar perfil: %w", err)
	}
	defer tx.Rollback()

	var cuentaID int64
	err = tx.QueryRow(`SELECT cuenta_id FROM profile WHERE id = ? AND cuenta_id IS NOT NULL`, id).Scan(&cuentaID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("editar perfil %d: no existe", id)
	}
	if err != nil {
		return fmt.Errorf("editar perfil: %w", err)
	}
	if err := validarNombrePerfil(tx, cuentaID, id, nombre); err != nil {
		return fmt.Errorf("editar perfil: %w", err)
	}
	if _, err := tx.Exec(`UPDATE profile SET name = ?, color = ? WHERE id = ?`, nombre, color, id); err != nil {
		return fmt.Errorf("editar perfil: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("editar perfil: %w", err)
	}
	return nil
}

// BorrarPerfil borra el perfil y su progreso, salvo que sea el último de la cuenta (ErrUltimoPerfil).
// El progreso se borra de forma explícita para no depender de ON DELETE CASCADE.
func (s *Store) BorrarPerfil(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("borrar perfil: %w", err)
	}
	defer tx.Rollback()

	var cuentaID int64
	err = tx.QueryRow(`SELECT cuenta_id FROM profile WHERE id = ? AND cuenta_id IS NOT NULL`, id).Scan(&cuentaID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("borrar perfil %d: no existe", id)
	}
	if err != nil {
		return fmt.Errorf("borrar perfil: %w", err)
	}
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM profile WHERE cuenta_id = ?`, cuentaID).Scan(&n); err != nil {
		return fmt.Errorf("borrar perfil: %w", err)
	}
	if n <= 1 {
		return fmt.Errorf("borrar perfil %d: %w", id, ErrUltimoPerfil)
	}
	if _, err := tx.Exec(`DELETE FROM progress WHERE profile_id = ?`, id); err != nil {
		return fmt.Errorf("borrar perfil: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM profile WHERE id = ?`, id); err != nil {
		return fmt.Errorf("borrar perfil: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("borrar perfil: %w", err)
	}
	return nil
}
