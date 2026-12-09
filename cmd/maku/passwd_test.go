package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/config"
)

func TestPasswdStdin(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "maku.yaml")
	orig := "raices: [" + dir + "]\nauth.password_hash: \"viejo\"\nhilos_audio: 3 # keep\n"
	if err := os.WriteFile(cfgPath, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	var aviso strings.Builder
	if err := passwd([]string{"--config", cfgPath, "--stdin"}, strings.NewReader("secreto\n"), &aviso); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aviso.String(), "maku cuenta clave <username>") {
		t.Errorf("missing the warning that points to maku cuenta clave: %q", aviso.String())
	}
	cfg, err := config.Cargar(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(cfg.PasswordHash), []byte("secreto")) != nil {
		t.Error("the hash does not verify the password")
	}
	datos, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(datos), "hilos_audio: 3 # keep\n") || strings.Contains(string(datos), "viejo") {
		t.Errorf("the rest of the file was not preserved:\n%s", datos)
	}
	if err := passwd([]string{"--config", cfgPath, "--stdin"}, strings.NewReader("\n"), io.Discard); err == nil {
		t.Error("an empty password must fail")
	}
}

func TestCompararLecturas(t *testing.T) {
	if err := compararLecturas("igual", "igual"); err != nil {
		t.Errorf("equal entries gave an error: %v", err)
	}
	if err := compararLecturas("igual", "distinta"); err == nil {
		t.Error("different entries must fail")
	}
}
