package auth

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTokenFirmado(t *testing.T) {
	clave, err := CargarOCrearClave(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ahora := time.Unix(1_000_000, 0)
	tok := Firmar(clave, "/stream/1", ahora.Add(time.Minute))

	if !VerificarToken(clave, "/stream/1", tok, ahora) {
		t.Error("a valid token should be accepted")
	}
	if VerificarToken(clave, "/stream/1", tok, ahora.Add(2*time.Minute)) {
		t.Error("an expired token should be rejected")
	}
	if VerificarToken(clave, "/stream/2", tok, ahora) {
		t.Error("a token for another resource should be rejected")
	}
	manipulado := tok[:len(tok)-2] + "AA"
	if manipulado == tok { // the signature already ended in "AA": change it to something else so the test does not fail randomly
		manipulado = tok[:len(tok)-2] + "BB"
	}
	if VerificarToken(clave, "/stream/1", manipulado, ahora) {
		t.Error("a tampered token should be rejected")
	}
	_, sig, _ := strings.Cut(tok, ".")
	if VerificarToken(clave, "/stream/1", "9999999999."+sig, ahora) {
		t.Error("a tampered expiry should be rejected")
	}
}

func TestClaveSePersiste(t *testing.T) {
	dir := t.TempDir()
	a, err := CargarOCrearClave(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := CargarOCrearClave(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 32 || !bytes.Equal(a, b) {
		t.Error("the key must be 32 bytes and reused")
	}
	if _, err := os.Stat(filepath.Join(dir, ArchivoClave)); err != nil {
		t.Errorf("the key was not persisted: %v", err)
	}
}
