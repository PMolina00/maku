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

// entornoP42 arranca el servidor con la cuenta admin (todas las casillas, 1 perfil, activa)
// y la cuenta sofi (usuario, solo solicitar, 2 perfiles, desactivada).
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
		t.Fatalf("falta la cuenta admin: %v", err)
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

// filaP42 devuelve el texto (sin etiquetas) de la fila de la tabla cuyo usuario es usuario,
// y cuántas casillas marcadas tiene.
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
		t.Fatalf("filas con el usuario %q: %d, quería 1", usuario, len(halladas))
	}
	marcadas := strings.Count(halladas[0], "checked")
	texto := regexp.MustCompile(`<[^>]*>`).ReplaceAllString(halladas[0], " ")
	return texto, marcadas
}

// CA-1 y CA-4: el admin recibe 200 con la tabla; la ruta existe sin tocar router.go.
func TestAceptacionP42CA1AdminVeLaTabla(t *testing.T) {
	srv, _, _, ck, _ := entornoP42(t)
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	if !strings.Contains(cuerpo, "<table") || !strings.Contains(cuerpo, "<tr") {
		t.Errorf("la página no contiene la tabla de cuentas")
	}
}

// CA-2: una cuenta de rol usuario recibe 403, con o sin la casilla administrar.
func TestAceptacionP42CA2Prohibido(t *testing.T) {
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
			t.Errorf("administrar=%t: estado %d, quería 403", administrar, r.StatusCode)
		}
		if !strings.Contains(cuerpo, "mk-error") {
			t.Errorf("administrar=%t: no es la página de error", administrar)
		}
		if strings.Contains(cuerpo, "sofi") {
			t.Errorf("administrar=%t: la respuesta incluye usuarios de otras cuentas", administrar)
		}
	}
}

// CA-3: una fila por cuenta con usuario, rol, casillas, estado y número de perfiles.
func TestAceptacionP42CA3FilasDeCuentas(t *testing.T) {
	srv, _, _, ck, _ := entornoP42(t)
	_, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	casos := []struct {
		usuario, rol, estado, perfiles string
		marcadas                       int
	}{
		{"admin", "admin", "activa", "1", 3},
		{"sofi", "usuario", "desactivada", "2", 1},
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
				t.Errorf("fila de %s: falta %q en %q", c.usuario, s, texto)
			}
		}
		if c.estado == "activa" && tiene("desactivada") {
			t.Errorf("fila de %s: no debería decir desactivada: %q", c.usuario, texto)
		}
		if marcadas != c.marcadas {
			t.Errorf("fila de %s: %d casillas marcadas, quería %d", c.usuario, marcadas, c.marcadas)
		}
	}
}

// CA-5: sin japonés, sin "PIN" ni "Infantil" y sin hojas ni estilos nuevos respecto a otra pantalla de admin.
func TestAceptacionP42CA5TextosYEstilos(t *testing.T) {
	srv, _, _, ck, _ := entornoP42(t)
	r, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	if regexp.MustCompile(`[\p{Hiragana}\p{Katakana}\p{Han}]`).MatchString(cuerpo) {
		t.Errorf("el HTML contiene caracteres japoneses")
	}
	if regexp.MustCompile(`\bPIN\b`).MatchString(cuerpo) || strings.Contains(cuerpo, "Infantil") {
		t.Errorf("el HTML contiene \"PIN\" o \"Infantil\"")
	}
	_, base := pedir(t, srv.URL+"/admin", ck, "")
	for _, etiqueta := range []string{"<style", "<link"} {
		if n, m := strings.Count(cuerpo, etiqueta), strings.Count(base, etiqueta); n > m {
			t.Errorf("%d etiquetas %s, más que las %d de /admin", n, etiqueta, m)
		}
	}
}
