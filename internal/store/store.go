// Package store persists the library in SQLite (modernc, no cgo).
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

// Store wraps the database connection.
type Store struct{ db *sql.DB }

// Abrir opens (or creates) the database at ruta, enables WAL, foreign keys and busy_timeout,
// and applies pending migrations.
//
// _txlock=immediate makes db.Begin() open with BEGIN IMMEDIATE: the write lock is taken at the
// start (waiting up to busy_timeout if another connection is writing) and not at the first INSERT
// or UPDATE, where SQLite in WAL mode returns SQLITE_BUSY without waiting if the transaction had
// already read. All store transactions write; read-only ones (ReadOnly) stay deferred.
func Abrir(ruta string) (*Store, error) {
	dsn := "file:" + ruta + "?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open database %q: %w", ruta, err)
	}
	s := &Store{db: db}
	if err := s.Migrar(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Cerrar closes the database.
func (s *Store) Cerrar() error { return s.db.Close() }

// Migrar applies the embedded migrations not yet applied; it is idempotent.
func (s *Store) Migrar() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (nombre TEXT PRIMARY KEY)`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	ficheros, err := migraciones.ReadDir("migraciones")
	if err != nil {
		return fmt.Errorf("read migrations: %w", err)
	}
	nombres := make([]string, 0, len(ficheros))
	for _, f := range ficheros {
		nombres = append(nombres, f.Name())
	}
	sort.Strings(nombres)
	for _, n := range nombres {
		var hecha int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE nombre = ?`, n).Scan(&hecha); err != nil {
			return fmt.Errorf("query migration %s: %w", n, err)
		}
		if hecha > 0 {
			continue
		}
		sqlTxt, err := migraciones.ReadFile("migraciones/" + n)
		if err != nil {
			return fmt.Errorf("read migration %s: %w", n, err)
		}
		tx, err := s.db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", n, err)
		}
		if _, err := tx.Exec(string(sqlTxt)); err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", n, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations(nombre) VALUES (?)`, n); err != nil {
			tx.Rollback()
			return fmt.Errorf("record migration %s: %w", n, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", n, err)
		}
	}
	return nil
}

// insertar runs an INSERT and returns the generated id.
func (s *Store) insertar(q string, args ...any) (int64, error) {
	r, err := s.db.Exec(q, args...)
	if err != nil {
		return 0, fmt.Errorf("insert: %w", err)
	}
	return r.LastInsertId()
}

// borrar deletes row id from a table (fixed name, never from external input).
func (s *Store) borrar(tabla string, id int64) error {
	if _, err := s.db.Exec(`DELETE FROM `+tabla+` WHERE id = ?`, id); err != nil {
		return fmt.Errorf("delete from %s: %w", tabla, err)
	}
	return nil
}

// CrearSesion stores the hash of a session token with its account, its profile (0 is stored as NULL) and its expiry.
func (s *Store) CrearSesion(hash string, cuentaID, perfilID int64, exp time.Time) error {
	var perfil any
	if perfilID != 0 {
		perfil = perfilID
	}
	if _, err := s.db.Exec(`INSERT INTO auth_session(hash, exp, cuenta_id, perfil_id) VALUES(?, ?, ?, ?)`,
		hash, exp.Unix(), cuentaID, perfil); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// SesionValida reports whether the session exists and has not expired at time ahora.
func (s *Store) SesionValida(hash string, ahora time.Time) (bool, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM auth_session WHERE hash = ? AND exp > ?`, hash, ahora.Unix()).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("query session: %w", err)
	}
	return n > 0, nil
}

// SesionDe returns the account and profile (0 if NULL) of the live session with that hash.
// existe is false, without error, if there is no live session with an account.
func (s *Store) SesionDe(hash string, ahora time.Time) (cuentaID, perfilID int64, existe bool, err error) {
	var perfil sql.NullInt64
	err = s.db.QueryRow(`SELECT cuenta_id, perfil_id FROM auth_session WHERE hash = ? AND exp > ? AND cuenta_id IS NOT NULL`,
		hash, ahora.Unix()).Scan(&cuentaID, &perfil)
	if err == sql.ErrNoRows {
		return 0, 0, false, nil
	}
	if err != nil {
		return 0, 0, false, fmt.Errorf("query account session: %w", err)
	}
	return cuentaID, perfil.Int64, true, nil
}

// BorrarSesionesDeCuenta deletes all of the account's sessions (it does not fail if there are none).
func (s *Store) BorrarSesionesDeCuenta(cuentaID int64) error {
	if _, err := s.db.Exec(`DELETE FROM auth_session WHERE cuenta_id = ?`, cuentaID); err != nil {
		return fmt.Errorf("delete account sessions: %w", err)
	}
	return nil
}

// FijarPerfilSesion stores the active profile of the session with that hash.
func (s *Store) FijarPerfilSesion(hash string, perfilID int64) error {
	if _, err := s.db.Exec(`UPDATE auth_session SET perfil_id = ? WHERE hash = ?`, perfilID, hash); err != nil {
		return fmt.Errorf("set session profile: %w", err)
	}
	return nil
}

// PrimerPerfilDe returns the account's lowest-id profile; false if it has none.
func (s *Store) PrimerPerfilDe(cuentaID int64) (int64, bool, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM profile WHERE cuenta_id = ? ORDER BY id LIMIT 1`, cuentaID).Scan(&id)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("query first profile: %w", err)
	}
	return id, true, nil
}

// BorrarSesion deletes the session with that hash (it does not fail if missing).
func (s *Store) BorrarSesion(hash string) error {
	if _, err := s.db.Exec(`DELETE FROM auth_session WHERE hash = ?`, hash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// BorrarSesionesCaducadas deletes the sessions that expired before ahora.
func (s *Store) BorrarSesionesCaducadas(ahora time.Time) error {
	if _, err := s.db.Exec(`DELETE FROM auth_session WHERE exp <= ?`, ahora.Unix()); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}
