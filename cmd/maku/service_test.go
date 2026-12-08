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
		t.Fatalf("no se pudo leer la unidad systemd: %v", err)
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
			t.Errorf("falta la sección %s", seccion)
		}
	}

	for _, limite := range []string{"MemoryMax=1G", "CPUWeight=20", "IOWeight=20", "Nice=5"} {
		if !tiene(limite) {
			t.Errorf("falta la línea %s", limite)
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
		t.Errorf("User debe ser un usuario dedicado distinto de root, y es %q", usuario)
	}
	if execStart == "" {
		t.Fatal("falta ExecStart")
	}
	campos := strings.Fields(execStart)
	if filepath.Base(campos[0]) != "maku" {
		t.Errorf("ExecStart debe invocar el binario maku, y es %q", campos[0])
	}
	if !strings.Contains(execStart, "--config") {
		t.Errorf("ExecStart debe incluir --config: %q", execStart)
	}
}

func TestUnidadSystemdVerify(t *testing.T) {
	ruta, err := exec.LookPath("systemd-analyze")
	if err != nil {
		t.Skip("systemd-analyze no está disponible")
	}
	// Se verifica una copia con permisos 0644: en checkouts sobre NTFS (WSL /mnt/c) el
	// original aparece como ejecutable y escribible por todos, y systemd lo avisa.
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
		// verify también avisa de que el binario no existe en esta máquina y de
		// otras unidades del sistema ajenas; solo cuentan las líneas de nuestra unidad.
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
			t.Errorf("systemd-analyze verify reporta errores: %s", strings.Join(errores, "\n"))
		}
	}
}
