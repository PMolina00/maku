package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ArchivoClave is the name of the HMAC key file inside the data directory.
const ArchivoClave = "clave_hmac"

const bytesClave = 32

// CargarOCrearClave reads the HMAC key from dir, or generates a random 32-byte one
// and persists it (0600) if it does not exist yet.
func CargarOCrearClave(dir string) ([]byte, error) {
	ruta := filepath.Join(dir, ArchivoClave)
	clave, err := os.ReadFile(ruta)
	if err == nil {
		if len(clave) != bytesClave {
			return nil, fmt.Errorf("HMAC key %q has %d bytes, expected %d", ruta, len(clave), bytesClave)
		}
		return clave, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("reading HMAC key %q: %w", ruta, err)
	}
	clave = make([]byte, bytesClave)
	if _, err := rand.Read(clave); err != nil {
		return nil, fmt.Errorf("generating HMAC key: %w", err)
	}
	if err := os.WriteFile(ruta, clave, 0o600); err != nil {
		return nil, fmt.Errorf("saving HMAC key %q: %w", ruta, err)
	}
	return clave, nil
}

// firma computes the HMAC-SHA256 of resource and expiry.
func firma(clave []byte, recurso string, exp int64) []byte {
	m := hmac.New(sha256.New, clave)
	fmt.Fprintf(m, "%d\n%s", exp, recurso)
	return m.Sum(nil)
}

// Firmar returns an "exp.signature" token valid for recurso until exp.
func Firmar(clave []byte, recurso string, exp time.Time) string {
	e := exp.Unix()
	return strconv.FormatInt(e, 10) + "." + base64.RawURLEncoding.EncodeToString(firma(clave, recurso, e))
}

// VerificarToken checks, in constant time, that token matches recurso
// and has not expired at the instant ahora.
func VerificarToken(clave []byte, recurso, token string, ahora time.Time) bool {
	expStr, sigStr, ok := strings.Cut(token, ".")
	if !ok {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || ahora.Unix() > exp {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(sigStr)
	if err != nil {
		return false
	}
	return hmac.Equal(sig, firma(clave, recurso, exp))
}
