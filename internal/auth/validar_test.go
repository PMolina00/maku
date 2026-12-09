package auth

import (
	"strings"
	"testing"
)

// The minimum is counted in characters and the maximum in bytes.
func TestValidarClave(t *testing.T) {
	casos := []struct {
		clave string
		err   error
	}{
		{"1234567", ErrClaveCorta},
		{"12345678", nil},
		{"ñññññññ", ErrClaveCorta}, // 7 characters, 14 bytes
		{"ññññññññ", nil},          // 8 characters, 16 bytes
		{strings.Repeat("a", 72), nil},
		{strings.Repeat("a", 73), ErrClaveLarga},
		{strings.Repeat("ñ", 37), ErrClaveLarga}, // 37 characters, 74 bytes
	}
	for _, c := range casos {
		if err := ValidarClave(c.clave); err != c.err {
			t.Errorf("ValidarClave(%q) = %v, want %v", c.clave, err, c.err)
		}
	}
}
