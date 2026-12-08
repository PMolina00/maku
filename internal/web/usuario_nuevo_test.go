package web

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/web/ui"
)

// Otros fallos de validación (clave corta, rol inválido) también devuelven 400 con la página de alta.
func TestAltaInvalidaPintaPaginaDeAlta(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	casos := []struct{ nombre, clave, rol string }{
		{"clave corta", "123", "usuario"},
		{"rol inválido", "clave1234", "root"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			est, _, cuerpo := altaP43(t, srv.URL, ck, "", url.Values{"usuario": {"nuevo"}, "clave": {c.clave}, "rol": {c.rol}})
			if est != http.StatusBadRequest {
				t.Fatalf("estado %d, quería 400", est)
			}
			if !strings.Contains(cuerpo, "Crear cuenta") || strings.Contains(cuerpo, "<table") || !strings.Contains(cuerpo, `value="nuevo"`) {
				t.Error("no es la página de alta con el usuario conservado")
			}
		})
	}
}

// La página de alta precarga usuario y rol y muestra el mensaje recibido.
func TestAdminUsuarioNuevoPrecarga(t *testing.T) {
	var sb strings.Builder
	if err := ui.AdminUsuarioNuevo("", "Ese usuario ya existe: elegí otro nombre.", "sofi", "admin").Render(context.Background(), &sb); err != nil {
		t.Fatal(err)
	}
	html := sb.String()
	if !strings.Contains(html, "Ese usuario ya existe") {
		t.Error("falta el mensaje")
	}
	if !strings.Contains(html, `value="sofi"`) {
		t.Error("no precarga el usuario")
	}
	if !regexp.MustCompile(`<option[^>]*value="admin"[^>]*selected|<option[^>]*selected[^>]*value="admin"`).MatchString(html) {
		t.Error("no preselecciona el rol admin")
	}
}
