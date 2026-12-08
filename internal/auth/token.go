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

// ArchivoClave es el nombre del archivo de la clave HMAC dentro del directorio de datos.
const ArchivoClave = "clave_hmac"

const bytesClave = 32

// CargarOCrearClave lee la clave HMAC de dir, o genera una aleatoria de 32 bytes
// y la persiste (0600) si aún no existe.
func CargarOCrearClave(dir string) ([]byte, error) {
	ruta := filepath.Join(dir, ArchivoClave)
	clave, err := os.ReadFile(ruta)
	if err == nil {
		if len(clave) != bytesClave {
			return nil, fmt.Errorf("la clave HMAC %q tiene %d bytes, se esperaban %d", ruta, len(clave), bytesClave)
		}
		return clave, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("leyendo la clave HMAC %q: %w", ruta, err)
	}
	clave = make([]byte, bytesClave)
	if _, err := rand.Read(clave); err != nil {
		return nil, fmt.Errorf("generando la clave HMAC: %w", err)
	}
	if err := os.WriteFile(ruta, clave, 0o600); err != nil {
		return nil, fmt.Errorf("guardando la clave HMAC %q: %w", ruta, err)
	}
	return clave, nil
}

// firma calcula el HMAC-SHA256 de recurso y caducidad.
func firma(clave []byte, recurso string, exp int64) []byte {
	m := hmac.New(sha256.New, clave)
	fmt.Fprintf(m, "%d\n%s", exp, recurso)
	return m.Sum(nil)
}

// Firmar devuelve un token "exp.firma" válido para recurso hasta exp.
func Firmar(clave []byte, recurso string, exp time.Time) string {
	e := exp.Unix()
	return strconv.FormatInt(e, 10) + "." + base64.RawURLEncoding.EncodeToString(firma(clave, recurso, e))
}

// VerificarToken comprueba, en tiempo constante, que token corresponde a recurso
// y que no ha caducado en el instante ahora.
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
