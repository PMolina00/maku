package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/store"
)

// entornoP42 starts the server with the admin account (all checkboxes, 1 profile, active)
// and the sofi account (user, only solicitar, 2 profiles, deactivated).
func entornoP42(t *testing.T) (*httptest.Server, *auth.Auth, *store.Store, *http.Cookie, int64) {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p42.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, err := a.NuevaSesion()
	if err != nil {
		t.Fatal(err)
	}
	admin, hay, err := st.CuentaPorUsuario("admin")
	if err != nil || !hay {
		t.Fatalf("missing the admin account: %v", err)
	}
	admin.Administrar, admin.Solicitar, admin.AutoAprobar, admin.Activa = true, true, true, true
	if err := st.ActualizarCuenta(admin); err != nil {
		t.Fatal(err)
	}
	sofiID, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearPerfil(sofiID, "sofi2", ""); err != nil {
		t.Fatal(err)
	}
	sofi, _, _ := st.CuentaPorID(sofiID)
	sofi.Activa = false
	if err := st.ActualizarCuenta(sofi); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{dir}, ClaveHMAC: claveTest,
		Admin: &AdminDeps{EstadoEscaneo: func() scan.Estado { return scan.Estado{} }, DirCache: dir, DirDatos: dir}}))
	t.Cleanup(srv.Close)
	return srv, a, st, &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}, sofiID
}

// filaP42 returns the text (without tags) of the table row whose user is usuario,
// and how many checked boxes it has.
func filaP42(t *testing.T, html, usuario string) (string, int) {
	t.Helper()
	celda := regexp.MustCompile(`>\s*` + regexp.QuoteMeta(usuario) + `\s*<`)
	var halladas []string
	for _, f := range strings.Split(html, "<tr")[1:] {
		if i := strings.Index(f, "</tr>"); i >= 0 {
			f = f[:i]
		}
		if celda.MatchString(f) {
			halladas = append(halladas, f)
		}
	}
	if len(halladas) != 1 {
		t.Fatalf("rows with user %q: %d, want 1", usuario, len(halladas))
	}
	marcadas := strings.Count(halladas[0], "checked")
	texto := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(halladas[0], " ")
	return texto, marcadas
}

// The admin gets 200 with the table; the route exists without touching router.go.
func TestAceptacionAdminVeLaTabla(t *testing.T) {
	srv, _, _, ck, _ := entornoP42(t)
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	if !strings.Contains(cuerpo, "<table") || !strings.Contains(cuerpo, "<tr") {
		t.Errorf("the page does not contain the accounts table")
	}
}

// An account with the user role gets 403, with or without the administrar checkbox.
func TestAceptacionUsuariosProhibido(t *testing.T) {
	srv, a, st, _, _ := entornoP42(t)
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	for _, administrar := range []bool{true, false} {
		nombre := "luis0"
		if administrar {
			nombre = "luis1"
		}
		id, err := st.CrearCuenta(store.Cuenta{Usuario: nombre, Hash: string(h), Rol: "usuario", Administrar: administrar, Activa: true, Creada: 1})
		if err != nil {
			t.Fatal(err)
		}
		tok, err := a.NuevaSesionDe(id)
		if err != nil {
			t.Fatal(err)
		}
		r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", &http.Cookie{Name: cookieSesion, Value: tok}, "")
		if r.StatusCode != http.StatusForbidden {
			t.Errorf("administrar=%t: status %d, want 403", administrar, r.StatusCode)
		}
		if !strings.Contains(cuerpo, "mk-error") {
			t.Errorf("administrar=%t: not the error page", administrar)
		}
		if strings.Contains(cuerpo, "sofi") {
			t.Errorf("administrar=%t: the response includes users of other accounts", administrar)
		}
	}
}

// One row per account with user, role, checkboxes, status and number of profiles.
func TestAceptacionFilasDeCuentas(t *testing.T) {
	srv, _, _, ck, _ := entornoP42(t)
	_, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	casos := []struct {
		usuario, rol, estado, perfiles string
		marcadas                       int
	}{
		{"admin", "admin", "active", "1", 3},
		{"sofi", "usuario", "disabled", "2", 1},
	}
	for _, c := range casos {
		texto, marcadas := filaP42(t, cuerpo, c.usuario)
		campos := strings.Fields(texto)
		tiene := func(s string) bool {
			for _, f := range campos {
				if f == s {
					return true
				}
			}
			return false
		}
		for _, s := range []string{c.rol, c.estado, c.perfiles} {
			if !tiene(s) {
				t.Errorf("row of %s: missing %q in %q", c.usuario, s, texto)
			}
		}
		if c.estado == "active" && tiene("disabled") {
			t.Errorf("row of %s: should not say deactivated: %q", c.usuario, texto)
		}
		if marcadas != c.marcadas {
			t.Errorf("row of %s: %d checked boxes, want %d", c.usuario, marcadas, c.marcadas)
		}
	}
}

// No Japanese, no "PIN" or "Kids" and no new sheets or styles compared to another admin screen.
func TestAceptacionTextosYEstilos(t *testing.T) {
	srv, _, _, ck, _ := entornoP42(t)
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	if regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`).MatchString(cuerpo) {
		t.Errorf("the HTML contains Japanese characters")
	}
	if regexp.MustCompile(`\bPIN\b`).MatchString(cuerpo) || strings.Contains(cuerpo, "Infantil") {
		t.Errorf("the HTML contains \"PIN\" or \"Kids\"")
	}
	_, base := pedir(t, srv.URL+"/admin", ck, "")
	for _, etiqueta := range []string{"<style", "<link"} {
		if n, m := strings.Count(cuerpo, etiqueta), strings.Count(base, etiqueta); n > m {
			t.Errorf("%d tags %s, more than the %d on /admin", n, etiqueta, m)
		}
	}
}
