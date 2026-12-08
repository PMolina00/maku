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
		t.Error("el token válido debería aceptarse")
	}
	if VerificarToken(clave, "/stream/1", tok, ahora.Add(2*time.Minute)) {
		t.Error("el token caducado debería rechazarse")
	}
	if VerificarToken(clave, "/stream/2", tok, ahora) {
		t.Error("el token de otro recurso debería rechazarse")
	}
	manipulado := tok[:len(tok)-2] + "AA"
	if manipulado == tok { // la firma ya acababa en "AA": cambia a otra cosa para que el test no falle al azar
		manipulado = tok[:len(tok)-2] + "BB"
	}
	if VerificarToken(clave, "/stream/1", manipulado, ahora) {
		t.Error("el token manipulado debería rechazarse")
	}
	_, sig, _ := strings.Cut(tok, ".")
	if VerificarToken(clave, "/stream/1", "9999999999."+sig, ahora) {
		t.Error("la caducidad manipulada debería rechazarse")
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
		t.Error("la clave debe tener 32 bytes y reutilizarse")
	}
	if _, err := os.Stat(filepath.Join(dir, ArchivoClave)); err != nil {
		t.Errorf("la clave no se persistió: %v", err)
	}
}
