package auth

import (
	"strings"
	"testing"
)

// El mínimo se cuenta en caracteres y el máximo en bytes.
func TestValidarClave(t *testing.T) {
	casos := []struct {
		clave string
		err   error
	}{
		{"1234567", ErrClaveCorta},
		{"12345678", nil},
		{"ñññññññ", ErrClaveCorta}, // 7 caracteres, 14 bytes
		{"ññññññññ", nil},          // 8 caracteres, 16 bytes
		{strings.Repeat("a", 72), nil},
		{strings.Repeat("a", 73), ErrClaveLarga},
		{strings.Repeat("ñ", 37), ErrClaveLarga}, // 37 caracteres, 74 bytes
	}
	for _, c := range casos {
		if err := ValidarClave(c.clave); err != c.err {
			t.Errorf("ValidarClave(%q) = %v, quería %v", c.clave, err, c.err)
		}
	}
}
