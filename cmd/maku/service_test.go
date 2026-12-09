package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const rutaUnidad = "../../deploy/maku.service"

func leerUnidad(t *testing.T) string {
	t.Helper()
	datos, err := os.ReadFile(rutaUnidad)
	if err != nil {
		t.Fatalf("could not read the systemd unit: %v", err)
	}
	return string(datos)
}

func TestUnidadSystemdContenido(t *testing.T) {
	contenido := leerUnidad(t)
	lineas := strings.Split(contenido, "\n")

	tiene := func(linea string) bool {
		for _, l := range lineas {
			if strings.TrimSpace(l) == linea {
				return true
			}
		}
		return false
	}

	for _, seccion := range []string{"[Unit]", "[Service]", "[Install]"} {
		if !tiene(seccion) {
			t.Errorf("missing section %s", seccion)
		}
	}

	for _, limite := range []string{"MemoryMax=1G", "CPUWeight=20", "IOWeight=20", "Nice=5"} {
		if !tiene(limite) {
			t.Errorf("missing line %s", limite)
		}
	}

	usuario := ""
	execStart := ""
	for _, l := range lineas {
		l = strings.TrimSpace(l)
		if v, ok := strings.CutPrefix(l, "User="); ok {
			usuario = strings.TrimSpace(v)
		}
		if v, ok := strings.CutPrefix(l, "ExecStart="); ok {
			execStart = strings.TrimSpace(v)
		}
	}
	if usuario == "" || usuario == "root" || usuario == "0" {
		t.Errorf("User must be a dedicated user other than root, and is %q", usuario)
	}
	if execStart == "" {
		t.Fatal("missing ExecStart")
	}
	campos := strings.Fields(execStart)
	if filepath.Base(campos[0]) != "maku" {
		t.Errorf("ExecStart must invoke the maku binary, and is %q", campos[0])
	}
	if !strings.Contains(execStart, "--config") {
		t.Errorf("ExecStart must include --config: %q", execStart)
	}
}

func TestUnidadSystemdVerify(t *testing.T) {
	ruta, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("systemd-analyze is not available")
	}
	// A copy with 0644 permissions is verified: in checkouts on NTFS (WSL /mnt/c) the
	// original shows up as executable and world-writable, and systemd warns about it.
	contenido, err := os.ReadFile(rutaUnidad)
	if err != nil {
		t.Fatal(err)
	}
	copia := filepath.Join(t.TempDir(), filepath.Base(rutaUnidad))
	if err := os.WriteFile(copia, contenido, 0o644); err != nil {
		t.Fatal(err)
	}
	salida, err := exec.Command(ruta, "verify", copia).CombinedOutput()
	if err != nil {
		// verify also warns that the binary does not exist on this machine and about
		// unrelated system units; only the lines about our unit count.
		nombre := filepath.Base(rutaUnidad)
		var errores []string
		for _, l := range strings.Split(string(salida), "\n") {
			if l == "" || !strings.Contains(l, nombre) ||
				strings.Contains(l, "Command /usr/local/bin/maku is not executable") ||
				strings.Contains(l, "Failed to prepare filename") {
				continue
			}
			errores = append(errores, l)
		}
		if len(errores) > 0 {
			t.Errorf("systemd-analyze verify reports errors: %s", strings.Join(errores, "\n"))
		}
	}
}
