package store

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// CA-8: CrearSesion guarda cuenta y perfil, y se leen igual con SesionDe.
func TestAceptacionCrearSesionConCuentaYPerfil(t *testing.T) {
	s := abrirTemp(t)
	cuenta := ok(s.CrearCuenta(cuentaDe("ana", "usuario", false, true)))
	perfil, hay, err := s.PrimerPerfilDe(cuenta)
	if err != nil || !hay {
		t.Fatalf("PrimerPerfilDe: %v, %v", hay, err)
	}
	ahora := time.Now()
	if err := s.CrearSesion("h1", cuenta, perfil, ahora.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	c, p, existe, err := s.SesionDe("h1", ahora)
	if err != nil || !existe || c != cuenta || p != perfil {
		t.Errorf("SesionDe = %d, %d, %v, %v; quería %d, %d, true", c, p, existe, err, cuenta, perfil)
	}
}

// CA-8: solo internal/auth y los tests de internal/store llaman a CrearSesion.
func TestAceptacionCrearSesionSoloDesdeAuth(t *testing.T) {
	raiz := filepath.Join("..", "..")
	err := filepath.WalkDir(raiz, func(ruta string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == ".git" || d.Name() == "node_modules") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(ruta, ".go") {
			return nil
		}
		b, err := os.ReadFile(ruta)
		if err != nil {
			return err
		}
		if !strings.Contains(string(b), ".CrearSesion(") {
			return nil
		}
		rel, _ := filepath.Rel(raiz, ruta)
		rel = filepath.ToSlash(rel)
		// Los tests de cualquier paquete pueden montar sesiones a mano; la regla es para el código de producción.
		if strings.HasPrefix(rel, "internal/auth/") || strings.HasSuffix(rel, "_test.go") {
			return nil
		}
		t.Errorf("%s llama a CrearSesion", rel)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
