// Package store persiste la biblioteca en SQLite (modernc, sin cgo).
package store

import (
	"database/sql"
	"embed"
	"fmt"
	"sort"
	"time"

	_ "modernc.org/sqlite"
)

//go:embed migraciones/*.sql
var migraciones embed.FS

// Store envuelve la conexión a la base de datos.
type Store struct{ db *sql.DB }

// Abrir abre (o crea) la base en ruta, activa WAL, claves foráneas y busy_timeout,
// y aplica las migraciones pendientes.
//
// _txlock=immediate hace que db.Begin() abra con BEGIN IMMEDIATE: el bloqueo de escritura se
// toma al empezar (esperando busy_timeout si otra conexión escribe) y no al primer INSERT o
// UPDATE, donde SQLite en WAL devuelve SQLITE_BUSY sin esperar si la transacción ya había leído.
// Todas las transacciones del store escriben; las de solo lectura (ReadOnly) siguen diferidas.
func Abrir(ruta string) (*Store, error) {
	dsn := "file:" + ruta + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("abrir la base %q: %w", ruta, err)
	}
	s := &Store{db: db}
	if err := s.Migrar(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Cerrar cierra la base.
func (s *Store) Cerrar() error { return s.db.Close() }

// Migrar aplica las migraciones embebidas aún no aplicadas; es idempotente.
func (s *Store) Migrar() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (nombre TEXT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("crear schema_migrations: %w", err)
	}
	ficheros, err := migraciones.ReadDir("migraciones")
	if err != nil {
		return fmt.Errorf("leer migraciones: %w", err)
	}
	nombres := make([]string, 0, len(ficheros))
	for _, f := range ficheros {
		nombres = append(nombres, f.Name())
	}
	sort.Strings(nombres)
	for _, n := range nombres {
		var hecha int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE nombre = ?`, n).Scan(&hecha); err != nil {
			return fmt.Errorf("consultar migración %s: %w", n, err)
		}
		if hecha > 0 {
			continue
		}
		sqlTxt, err := migraciones.ReadFile("migraciones/" + n)
		if err != nil {
			return fmt.Errorf("leer migración %s: %w", n, err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("iniciar migración %s: %w", n, err)
		}
		if _, err := tx.Exec(string(sqlTxt)); err != nil {
			tx.Rollback()
			return fmt.Errorf("aplicar migración %s: %w", n, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(nombre) VALUES (?)`, n); err != nil {
			tx.Rollback()
			return fmt.Errorf("registrar migración %s: %w", n, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("confirmar migración %s: %w", n, err)
		}
	}
	return nil
}

// insertar ejecuta un INSERT y devuelve el id generado.
func (s *Store) insertar(q string, args ...any) (int64, error) {
	r, err := s.db.Exec(q, args...)
	if err != nil {
		return 0, fmt.Errorf("insertar: %w", err)
	}
	return r.LastInsertId()
}

// borrar elimina la fila id de una tabla (nombre fijo, nunca de entrada externa).
func (s *Store) borrar(tabla string, id int64) error {
	if _, err := s.db.Exec(`DELETE FROM `+tabla+` WHERE id = ?`, id); err != nil {
		return fmt.Errorf("borrar de %s: %w", tabla, err)
	}
	return nil
}

// CrearSesion guarda el hash de un token de sesión con su cuenta, su perfil (0 se guarda como NULL) y su caducidad.
func (s *Store) CrearSesion(hash string, cuentaID, perfilID int64, exp time.Time) error {
	var perfil any
	if perfilID != 0 {
		perfil = perfilID
	}
	if _, err := s.db.Exec(`INSERT INTO auth_session(hash, exp, cuenta_id, perfil_id) VALUES(?, ?, ?, ?)`,
		hash, exp.Unix(), cuentaID, perfil); err != nil {
		return fmt.Errorf("crear sesión: %w", err)
	}
	return nil
}

// SesionValida indica si existe la sesión y no ha caducado en el instante ahora.
func (s *Store) SesionValida(hash string, ahora time.Time) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM auth_session WHERE hash = ? AND exp > ?`, hash, ahora.Unix()).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("consultar sesión: %w", err)
	}
	return n > 0, nil
}

// SesionDe devuelve la cuenta y el perfil (0 si es NULL) de la sesión vigente con ese hash.
// existe es falso, sin error, si no hay sesión vigente con cuenta.
func (s *Store) SesionDe(hash string, ahora time.Time) (cuentaID, perfilID int64, existe bool, err error) {
	var perfil sql.NullInt64
	err = s.db.QueryRow(`SELECT cuenta_id, perfil_id FROM auth_session WHERE hash = ? AND exp > ? AND cuenta_id IS NOT NULL`,
		hash, ahora.Unix()).Scan(&cuentaID, &perfil)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("consultar sesión de cuenta: %w", err)
	}
	return cuentaID, perfil.Int64, true, nil
}

// BorrarSesionesDeCuenta elimina todas las sesiones de la cuenta (no falla si no hay).
func (s *Store) BorrarSesionesDeCuenta(cuentaID int64) error {
	if _, err := s.db.Exec(`DELETE FROM auth_session WHERE cuenta_id = ?`, cuentaID); err != nil {
		return fmt.Errorf("borrar sesiones de la cuenta: %w", err)
	}
	return nil
}

// FijarPerfilSesion guarda el perfil activo de la sesión con ese hash.
func (s *Store) FijarPerfilSesion(hash string, perfilID int64) error {
	if _, err := s.db.Exec(`UPDATE auth_session SET perfil_id = ? WHERE hash = ?`, perfilID, hash); err != nil {
		return fmt.Errorf("fijar perfil de la sesión: %w", err)
	}
	return nil
}

// PrimerPerfilDe devuelve el perfil de menor id de la cuenta; falso si no tiene perfiles.
func (s *Store) PrimerPerfilDe(cuentaID int64) (int64, bool, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM profile WHERE cuenta_id = ? ORDER BY id LIMIT 1`, cuentaID).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("consultar primer perfil: %w", err)
	}
	return id, true, nil
}

// BorrarSesion elimina la sesión con ese hash (no falla si no existe).
func (s *Store) BorrarSesion(hash string) error {
	if _, err := s.db.Exec(`DELETE FROM auth_session WHERE hash = ?`, hash); err != nil {
		return fmt.Errorf("borrar sesión: %w", err)
	}
	return nil
}

// BorrarSesionesCaducadas elimina las sesiones vencidas antes de ahora.
func (s *Store) BorrarSesionesCaducadas(ahora time.Time) error {
	if _, err := s.db.Exec(`DELETE FROM auth_session WHERE exp <= ?`, ahora.Unix()); err != nil {
		return fmt.Errorf("borrar sesiones caducadas: %w", err)
	}
	return nil
}
