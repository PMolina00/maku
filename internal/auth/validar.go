package auth

import (
	"errors"
	"unicode/utf8"
)

// Password limits: the minimum is counted in characters and the maximum in bytes,
// because bcrypt only uses the first 72 bytes.
const (
	MinClave      = 8
	MaxClaveBytes = 72
)

// Errors returned by ValidarClave and ValidarUsuario.
var (
	ErrClaveCorta        = errors.New("the password must be at least 8 characters long")
	ErrClaveLarga        = errors.New("the password can be at most 72 bytes long")
	ErrUsuarioCaracteres = errors.New("the username can only contain letters without accents, digits, dots, hyphens and underscores")
	ErrUsuarioLongitud   = errors.New("the username must be between 3 and 32 characters long")
)

// ValidarClave checks the length of a new password (sign-up, change and reset).
func ValidarClave(clave string) error {
	if utf8.RuneCountInString(clave) < MinClave {
		return ErrClaveCorta
	}
	if len(clave) > MaxClaveBytes {
		return ErrClaveLarga
	}
	return nil
}

// ValidarUsuario checks a new username: 3 to 32 ASCII characters among
// letters, digits, dots, hyphens and underscores.
func ValidarUsuario(usuario string) error {
	for _, ch := range usuario {
		if !(ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9' || ch == '.' || ch == '-' || ch == '_') {
			return ErrUsuarioCaracteres
		}
	}
	if len(usuario) < 3 || len(usuario) > 32 {
		return ErrUsuarioLongitud
	}
	return nil
}
