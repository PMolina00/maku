package auth

import (
	"errors"
	"unicode/utf8"
)

// Límites de las contraseñas: el mínimo se cuenta en caracteres y el máximo en bytes,
// porque bcrypt solo usa los primeros 72 bytes.
const (
	MinClave      = 8
	MaxClaveBytes = 72
)

// Errores de ValidarClave y ValidarUsuario.
var (
	ErrClaveCorta        = errors.New("la contraseña debe tener al menos 8 caracteres")
	ErrClaveLarga        = errors.New("la contraseña puede tener como máximo 72 bytes")
	ErrUsuarioCaracteres = errors.New("el usuario solo puede tener letras sin tildes, números, punto, guion y guion bajo")
	ErrUsuarioLongitud   = errors.New("el usuario debe tener entre 3 y 32 caracteres")
)

// ValidarClave comprueba la longitud de una contraseña nueva (alta, cambio y restablecimiento).
func ValidarClave(clave string) error {
	if utf8.RuneCountInString(clave) < MinClave {
		return ErrClaveCorta
	}
	if len(clave) > MaxClaveBytes {
		return ErrClaveLarga
	}
	return nil
}

// ValidarUsuario comprueba un nombre de usuario nuevo: de 3 a 32 caracteres ASCII entre
// letras, números, punto, guion y guion bajo.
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
