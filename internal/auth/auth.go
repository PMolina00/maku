// Package auth gestiona la contraseña única, las sesiones y el límite de intentos de login.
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

// DuracionSesion es la vida de una sesión desde el login.
const DuracionSesion = 30 * 24 * time.Hour

const (
	maxIntentos  = 5
	ventanaLogin = time.Minute
	bytesDeToken = 32
)

// Auth verifica la contraseña, administra sesiones y limita intentos.
type Auth struct {
	hash  []byte
	st    *store.Store
	ahora func() time.Time

	senueloUna sync.Once
	senuelo    []byte

	mu       sync.Mutex
	intentos map[string][]time.Time
}

// Nuevo crea un Auth. Con hash bcrypt vacío ninguna contraseña será válida.
func Nuevo(hashBcrypt string, st *store.Store) *Auth {
	return &Auth{hash: []byte(hashBcrypt), st: st, ahora: time.Now, intentos: map[string][]time.Time{}}
}

// Verificar comprueba la contraseña contra el hash bcrypt configurado.
func (a *Auth) Verificar(clave string) bool {
	if len(a.hash) == 0 {
		return false
	}
	return bcrypt.CompareHashAndPassword(a.hash, []byte(clave)) == nil
}

// hashSenuelo devuelve un hash bcrypt de coste por defecto, generado una sola vez.
func (a *Auth) hashSenuelo() []byte {
	a.senueloUna.Do(func() {
		a.senuelo, _ = bcrypt.GenerateFromPassword([]byte("senuelo"), bcrypt.DefaultCost)
	})
	return a.senuelo
}

// VerificarCuenta devuelve la cuenta y true solo si existe, está activa y la clave es correcta.
// Con usuario inexistente gasta igualmente una comparación bcrypt.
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

// Sembrar crea la cuenta admin con el hash configurado si no hay ninguna cuenta.
func (a *Auth) Sembrar() error {
	cuentas, err := a.st.ListarCuentas()
	if err != nil {
		return fmt.Errorf("sembrar admin: %w", err)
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
		return fmt.Errorf("sembrar admin: %w", err)
	}
	return nil
}

func hashDeToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// abrirSesion crea una sesión de la cuenta y el perfil dados y devuelve el token y su caducidad.
func (a *Auth) abrirSesion(cuentaID, perfilID int64) (string, time.Time, error) {
	b := make([]byte, bytesDeToken)
	if _, err := rand.Read(b); err != nil {
		return "", time.Time{}, fmt.Errorf("generar token de sesión: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	exp := a.ahora().Add(DuracionSesion)
	_ = a.st.BorrarSesionesCaducadas(a.ahora()) // limpieza oportunista
	if err := a.st.CrearSesion(hashDeToken(token), cuentaID, perfilID, exp); err != nil {
		return "", time.Time{}, err
	}
	return token, exp, nil
}

// NuevaSesionDe abre una sesión de la cuenta, sin perfil activo, y devuelve el token.
func (a *Auth) NuevaSesionDe(cuentaID int64) (string, error) {
	token, _, err := a.abrirSesion(cuentaID, 0)
	return token, err
}

// Sesion devuelve la cuenta y el perfil activo (0 si no hay) de un token vigente con cuenta activa.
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

// FijarPerfil hace activo el perfil en la sesión del token, solo si pertenece a la cuenta de la sesión.
func (a *Auth) FijarPerfil(token string, perfilID int64) error {
	cuentaID, _, hay, err := a.st.SesionDe(hashDeToken(token), a.ahora())
	if err != nil {
		return fmt.Errorf("fijar perfil: %w", err)
	}
	if !hay {
		return errors.New("fijar perfil: sesión no válida")
	}
	p, hay, err := a.st.PerfilDe(perfilID)
	if err != nil {
		return fmt.Errorf("fijar perfil: %w", err)
	}
	if !hay || p.CuentaID != cuentaID {
		return fmt.Errorf("fijar perfil: el perfil %d no es de la cuenta de la sesión", perfilID)
	}
	return a.st.FijarPerfilSesion(hashDeToken(token), perfilID)
}

// PerfilesDe devuelve los perfiles de la cuenta.
func (a *Auth) PerfilesDe(cuentaID int64) ([]store.Perfil, error) {
	return a.st.PerfilesDe(cuentaID)
}

// Valida indica si el token corresponde a una sesión vigente de una cuenta activa.
func (a *Auth) Valida(token string) bool {
	_, _, ok := a.Sesion(token)
	return ok
}

// NuevaSesion abre una sesión de admin con su primer perfil, sembrando admin si hace falta.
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
		return "", time.Time{}, fmt.Errorf("sesión de admin: %w", err)
	}
	if !hay {
		return "", time.Time{}, fmt.Errorf("sesión de admin: no existe la cuenta")
	}
	perfil, _, err := a.st.PrimerPerfilDe(admin.ID)
	if err != nil {
		return "", time.Time{}, err
	}
	return a.abrirSesion(admin.ID, perfil)
}

// crearAdminAleatorio crea admin con una contraseña aleatoria que nadie conoce.
func (a *Auth) crearAdminAleatorio() error {
	b := make([]byte, bytesDeToken)
	if _, err := rand.Read(b); err != nil {
		return fmt.Errorf("generar clave aleatoria: %w", err)
	}
	h, err := bcrypt.GenerateFromPassword(b, bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash de clave aleatoria: %w", err)
	}
	_, err = a.st.CrearCuenta(store.Cuenta{
		Usuario: "admin", Hash: string(h), Rol: "admin",
		Administrar: true, Solicitar: true, AutoAprobar: true,
		Activa: true, Creada: a.ahora().Unix(),
	})
	return err
}

// CerrarSesion invalida el token.
func (a *Auth) CerrarSesion(token string) error {
	return a.st.BorrarSesion(hashDeToken(token))
}

// CerrarSesionesDe invalida todas las sesiones de la cuenta.
func (a *Auth) CerrarSesionesDe(cuentaID int64) error {
	if err := a.st.BorrarSesionesDeCuenta(cuentaID); err != nil {
		return fmt.Errorf("cerrar sesiones de la cuenta: %w", err)
	}
	return nil
}

// PermitirIntento registra un intento de login desde ip y devuelve false si
// ya hubo maxIntentos en el último minuto.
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
