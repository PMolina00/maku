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

// Other validation failures (short password, invalid role) also return 400 with the sign-up page.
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
				t.Fatalf("status %d, want 400", est)
			}
			if !strings.Contains(cuerpo, "Create account") || strings.Contains(cuerpo, "<table") || !strings.Contains(cuerpo, `value="nuevo"`) {
				t.Error("not the sign-up page with the user preserved")
			}
		})
	}
}

// The sign-up page prefills user and role and shows the message received.
func TestAdminUsuarioNuevoPrecarga(t *testing.T) {
	var sb strings.Builder
	if err := ui.AdminUsuarioNuevo("", "That username already exists: choose another one.", "sofi", "admin").Render(context.Background(), &sb); err != nil {
		t.Fatal(err)
	}
	html := sb.String()
	if !strings.Contains(html, "That username already exists") {
		t.Error("missing the message")
	}
	if !strings.Contains(html, `value="sofi"`) {
		t.Error("does not prefill the user")
	}
	if !regexp.MustCompile(`<option[^>]*value="admin"[^>]*selected|<option[^>]*selected[^>]*value="admin"`).MatchString(html) {
		t.Error("does not preselect the admin role")
	}
}
