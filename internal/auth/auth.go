// Package auth handles account passwords, sessions and login attempt limiting.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

// DuracionSesion is the lifetime of a session from login.
const DuracionSesion = 30 * 24 * time.Hour

const (
	maxIntentos  = 5
	ventanaLogin = time.Minute
	bytesDeToken = 32
)

// Auth verifies passwords, manages sessions and limits attempts.
type Auth struct {
	hash  []byte
	st    *store.Store
	ahora func() time.Time

	senueloUna sync.Once
	senuelo    []byte

	mu       sync.Mutex
	intentos map[string][]time.Time
}

// Nuevo creates an Auth. With an empty bcrypt hash no password will be valid.
func Nuevo(hashBcrypt string, st *store.Store) *Auth {
	return &Auth{hash: []byte(hashBcrypt), st: st, ahora: time.Now, intentos: map[string][]time.Time{}}
}

// hashSenuelo returns a default-cost bcrypt hash, generated only once.
func (a *Auth) hashSenuelo() []byte {
	a.senueloUna.Do(func() {
		a.senuelo, _ = bcrypt.GenerateFromPassword([]byte("senuelo"), bcrypt.DefaultCost)
	})
	return a.senuelo
}

// VerificarCuenta returns the account and true only if it exists, is active and the password is correct.
// For a nonexistent user it still spends a bcrypt comparison.
func (a *Auth) VerificarCuenta(usuario, clave string) (store.Cuenta, bool) {
	c, hay, err := a.st.CuentaPorUsuario(usuario)
	if err != nil || !hay {
		_ = bcrypt.CompareHashAndPassword(a.hashSenuelo(), []byte(clave))
		return store.Cuenta{}, false
	}
	if bcrypt.CompareHashAndPassword([]byte(c.Hash), []byte(clave)) != nil || !c.Activa {
		return store.Cuenta{}, false
	}
	return c, true
}

// Sembrar creates the admin account with the configured hash if there are no accounts.
func (a *Auth) Sembrar() error {
	cuentas, err := a.st.ListarCuentas()
	if err != nil {
		return fmt.Errorf("seeding admin: %w", err)
	}
	if len(cuentas) > 0 || len(a.hash) == 0 {
		return nil
	}
	_, err = a.st.CrearCuenta(store.Cuenta{
		Usuario: "admin", Hash: string(a.hash), Rol: "admin",
		Administrar: true, Solicitar: true, AutoAprobar: true,
		Activa: true, Creada: a.ahora().Unix(),
	})
	if err != nil {
		return fmt.Errorf("seeding admin: %w", err)
	}
	return nil
}

func hashDeToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// abrirSesion creates a session for the given account and profile and returns the token and its expiry.
func (a *Auth) abrirSesion(cuentaID, perfilID int64) (string, time.Time, error) {
	b := make([]byte, bytesDeToken)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, fmt.Errorf("generating session token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	exp := a.ahora().Add(DuracionSesion)
	_ = a.st.BorrarSesionesCaducadas(a.ahora()) // opportunistic cleanup
	if err := a.st.CrearSesion(hashDeToken(token), cuentaID, perfilID, exp); err != nil {
		return "", time.Time{}, err
	}
	return token, exp, nil
}

// NuevaSesionDe opens a session for the account, with no active profile, and returns the token.
func (a *Auth) NuevaSesionDe(cuentaID int64) (string, error) {
	token, _, err := a.abrirSesion(cuentaID, 0)
	return token, err
}

// Sesion returns the account and the active profile (0 if none) for a valid token with an active account.
func (a *Auth) Sesion(token string) (store.Cuenta, int64, bool) {
	if token == "" {
		return store.Cuenta{}, 0, false
	}
	cuentaID, perfilID, hay, err := a.st.SesionDe(hashDeToken(token), a.ahora())
	if err != nil || !hay {
		return store.Cuenta{}, 0, false
	}
	c, hay, err := a.st.CuentaPorID(cuentaID)
	if err != nil || !hay || !c.Activa {
		return store.Cuenta{}, 0, false
	}
	return c, perfilID, true
}

// FijarPerfil makes the profile active in the token's session, only if it belongs to the session's account.
func (a *Auth) FijarPerfil(token string, perfilID int64) error {
	cuentaID, _, hay, err := a.st.SesionDe(hashDeToken(token), a.ahora())
	if err != nil {
		return fmt.Errorf("setting profile: %w", err)
	}
	if !hay {
		return errors.New("setting profile: invalid session")
	}
	p, hay, err := a.st.PerfilDe(perfilID)
	if err != nil {
		return fmt.Errorf("setting profile: %w", err)
	}
	if !hay || p.CuentaID != cuentaID {
		return fmt.Errorf("setting profile: profile %d does not belong to the session account", perfilID)
	}
	return a.st.FijarPerfilSesion(hashDeToken(token), perfilID)
}

// PerfilesDe returns the account's profiles.
func (a *Auth) PerfilesDe(cuentaID int64) ([]store.Perfil, error) {
	return a.st.PerfilesDe(cuentaID)
}

// Valida reports whether the token belongs to a valid session of an active account.
func (a *Auth) Valida(token string) bool {
	_, _, ok := a.Sesion(token)
	return ok
}

// NuevaSesion opens an admin session with its first profile, seeding admin if needed.
func (a *Auth) NuevaSesion() (string, time.Time, error) {
	admin, hay, err := a.st.CuentaPorUsuario("admin")
	if err == nil && !hay {
		if err = a.Sembrar(); err == nil {
			admin, hay, err = a.st.CuentaPorUsuario("admin")
		}
	}
	if err == nil && !hay {
		err = a.crearAdminAleatorio()
		if err == nil {
			admin, hay, err = a.st.CuentaPorUsuario("admin")
		}
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("admin session: %w", err)
	}
	if !hay {
		return "", time.Time{}, fmt.Errorf("admin session: account does not exist")
	}
	perfil, _, err := a.st.PrimerPerfilDe(admin.ID)
	if err != nil {
		return "", time.Time{}, err
	}
	return a.abrirSesion(admin.ID, perfil)
}

// crearAdminAleatorio creates admin with a random password nobody knows.
func (a *Auth) crearAdminAleatorio() error {
	b := make([]byte, bytesDeToken)
	if _, err := rand.Read(b); err != nil {
		return fmt.Errorf("generating random password: %w", err)
	}
	h, err := bcrypt.GenerateFromPassword(b, bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hashing random password: %w", err)
	}
	_, err = a.st.CrearCuenta(store.Cuenta{
		Usuario: "admin", Hash: string(h), Rol: "admin",
		Administrar: true, Solicitar: true, AutoAprobar: true,
		Activa: true, Creada: a.ahora().Unix(),
	})
	return err
}

// CerrarSesion invalidates the token.
func (a *Auth) CerrarSesion(token string) error {
	return a.st.BorrarSesion(hashDeToken(token))
}

// CerrarSesionesDe invalidates all of the account's sessions.
func (a *Auth) CerrarSesionesDe(cuentaID int64) error {
	if err := a.st.BorrarSesionesDeCuenta(cuentaID); err != nil {
		return fmt.Errorf("closing account sessions: %w", err)
	}
	return nil
}

// PermitirIntento records a login attempt from ip and returns false if
// there were already maxIntentos in the last minute.
func (a *Auth) PermitirIntento(ip string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	ahora := a.ahora()
	recientes := a.intentos[ip][:0]
	for _, t := range a.intentos[ip] {
		if ahora.Sub(t) < ventanaLogin {
			recientes = append(recientes, t)
		}
	}
	if len(recientes) >= maxIntentos {
		a.intentos[ip] = recientes
		return false
	}
	a.intentos[ip] = append(recientes, ahora)
	return true
}
