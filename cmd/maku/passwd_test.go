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
	orig := "raices: [" + dir + "]\nauth.password_hash: \"viejo\"\nhilos_audio: 3 # conservar\n"
	if err := os.WriteFile(cfgPath, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	var aviso strings.Builder
	if err := passwd([]string{"--config", cfgPath, "--stdin"}, strings.NewReader("secreto\n"), &aviso); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(aviso.String(), "maku cuenta clave <usuario>") {
		t.Errorf("falta el aviso que remite a maku cuenta clave: %q", aviso.String())
	}
	cfg, err := config.Cargar(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(cfg.PasswordHash), []byte("secreto")) != nil {
		t.Error("el hash no verifica la contraseña")
	}
	datos, _ := os.ReadFile(cfgPath)
	if !strings.Contains(string(datos), "hilos_audio: 3 # conservar\n") || strings.Contains(string(datos), "viejo") {
		t.Errorf("el resto del archivo no se conservó:\n%s", datos)
	}
	if err := passwd([]string{"--config", cfgPath, "--stdin"}, strings.NewReader("\n"), io.Discard); err == nil {
		t.Error("una contraseña vacía debe dar error")
	}
}

func TestCompararLecturas(t *testing.T) {
	if err := compararLecturas("igual", "igual"); err != nil {
		t.Errorf("lecturas iguales dieron error: %v", err)
	}
	if err := compararLecturas("igual", "distinta"); err == nil {
		t.Error("lecturas distintas deben dar error")
	}
}
