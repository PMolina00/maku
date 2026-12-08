package store

import (
	"database/sql"
	"errors"
	"fmt"
)

// ErrUsuarioRepetido indica que ya existe una cuenta con ese usuario.
var ErrUsuarioRepetido = errors.New("el usuario ya existe")

// Cuenta es una cuenta de usuario con su rol y sus casillas de permiso.
type Cuenta struct {
	ID                     int64
	Usuario, Hash, Rol     string
	Administrar, Solicitar bool
	AutoAprobar, Activa    bool
	Creada                 int64
}

const columnasCuenta = `id, usuario, hash, rol, administrar, solicitar, auto_aprobar, activa, creada`

type escaneable interface{ Scan(...any) error }

func escanearCuenta(r escaneable) (Cuenta, error) {
	var c Cuenta
	err := r.Scan(&c.ID, &c.Usuario, &c.Hash, &c.Rol, &c.Administrar, &c.Solicitar, &c.AutoAprobar, &c.Activa, &c.Creada)
	return c, err
}

// CrearCuenta inserta la cuenta y deja un perfil ligado a ella, en una transacción.
func (s *Store) CrearCuenta(c Cuenta) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, fmt.Errorf("crear cuenta: %w", err)
	}
	defer tx.Rollback()

	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM cuenta WHERE usuario = ? COLLATE NOCASE`, c.Usuario).Scan(&n); err != nil {
		return 0, fmt.Errorf("crear cuenta: %w", err)
	}
	if n > 0 {
		return 0, fmt.Errorf("crear cuenta %q: %w", c.Usuario, ErrUsuarioRepetido)
	}
	res, err := tx.Exec(`INSERT INTO cuenta(usuario, hash, rol, administrar, solicitar, auto_aprobar, activa, creada)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		c.Usuario, c.Hash, c.Rol, c.Administrar, c.Solicitar, c.AutoAprobar, c.Activa, c.Creada)
	if err != nil {
		return 0, fmt.Errorf("crear cuenta: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("crear cuenta: %w", err)
	}
	res, err = tx.Exec(`UPDATE profile SET cuenta_id = ?, name = ?
		WHERE id = (SELECT MIN(id) FROM profile WHERE cuenta_id IS NULL)`, id, c.Usuario)
	if err != nil {
		return 0, fmt.Errorf("adoptar perfil: %w", err)
	}
	if adoptados, _ := res.RowsAffected(); adoptados == 0 {
		if _, err := tx.Exec(`INSERT INTO profile(name, cuenta_id) VALUES (?, ?)`, c.Usuario, id); err != nil {
			return 0, fmt.Errorf("crear perfil: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("crear cuenta: %w", err)
	}
	return id, nil
}

func (s *Store) buscarCuenta(donde string, arg any) (Cuenta, bool, error) {
	c, err := escanearCuenta(s.db.QueryRow(`SELECT `+columnasCuenta+` FROM cuenta WHERE `+donde, arg))
	if errors.Is(err, sql.ErrNoRows) {
		return Cuenta{}, false, nil
	}
	if err != nil {
		return Cuenta{}, false, fmt.Errorf("buscar cuenta: %w", err)
	}
	return c, true, nil
}

// CuentaPorUsuario busca por usuario sin distinguir mayúsculas.
func (s *Store) CuentaPorUsuario(usuario string) (Cuenta, bool, error) {
	return s.buscarCuenta(`usuario = ? COLLATE NOCASE`, usuario)
}

// CuentaPorID busca por id.
func (s *Store) CuentaPorID(id int64) (Cuenta, bool, error) {
	return s.buscarCuenta(`id = ?`, id)
}

// ListarCuentas devuelve todas las cuentas ordenadas por id.
func (s *Store) ListarCuentas() ([]Cuenta, error) {
	rows, err := s.db.Query(`SELECT ` + columnasCuenta + ` FROM cuenta ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("listar cuentas: %w", err)
	}
	defer rows.Close()
	var out []Cuenta
	for rows.Next() {
		c, err := escanearCuenta(rows)
		if err != nil {
			return nil, fmt.Errorf("listar cuentas: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listar cuentas: %w", err)
	}
	return out, nil
}

// ActualizarCuenta guarda hash, rol, permisos y estado de la cuenta c.ID.
func (s *Store) ActualizarCuenta(c Cuenta) error {
	_, err := s.db.Exec(`UPDATE cuenta SET hash = ?, rol = ?, administrar = ?, solicitar = ?, auto_aprobar = ?, activa = ?
		WHERE id = ?`, c.Hash, c.Rol, c.Administrar, c.Solicitar, c.AutoAprobar, c.Activa, c.ID)
	if err != nil {
		return fmt.Errorf("actualizar cuenta: %w", err)
	}
	return nil
}

// BorrarCuenta borra la cuenta, sus perfiles y el progreso de esos perfiles, en una transacción.
func (s *Store) BorrarCuenta(id int64) error {
	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("borrar cuenta: %w", err)
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM profile WHERE cuenta_id = ?`, id); err != nil {
		return fmt.Errorf("borrar perfiles de la cuenta: %w", err)
	}
	if _, err := tx.Exec(`DELETE FROM cuenta WHERE id = ?`, id); err != nil {
		return fmt.Errorf("borrar cuenta: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("borrar cuenta: %w", err)
	}
	return nil
}

// ContarAdmins cuenta las cuentas activas con rol admin.
func (s *Store) ContarAdmins() (int, error) {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM cuenta WHERE activa = 1 AND rol = 'admin'`).Scan(&n); err != nil {
		return 0, fmt.Errorf("contar admins: %w", err)
	}
	return n, nil
}
