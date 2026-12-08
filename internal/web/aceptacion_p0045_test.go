package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// entorno45 agrupa un servidor real con dos cuentas (ana y beto) y sesiones abiertas.
type entorno45 struct {
	srv                      *httptest.Server
	a                        *auth.Auth
	st                       *store.Store
	cli                      *http.Client
	anaID                    int64
	tokAna, tokAna2, tokBeto string
	perfil                   int64
}

func nuevoEntorno45(t *testing.T) *entorno45 {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("claveanterior"), bcrypt.MinCost)
	a := auth.Nuevo("", st)
	anaID, err := st.CrearCuenta(store.Cuenta{Usuario: "ana45", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	betoID, err := st.CrearCuenta(store.Cuenta{Usuario: "beto45", Hash: string(h), Rol: "admin", Administrar: true, Solicitar: true, AutoAprobar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	e := &entorno45{a: a, st: st, anaID: anaID}
	if e.tokAna, err = a.NuevaSesionDe(anaID); err != nil {
		t.Fatal(err)
	}
	if e.tokAna2, err = a.NuevaSesionDe(anaID); err != nil {
		t.Fatal(err)
	}
	if e.tokBeto, err = a.NuevaSesionDe(betoID); err != nil {
		t.Fatal(err)
	}
	if e.perfil, err = st.CrearPerfil(anaID, "Ana cuenta45", "#445566"); err != nil {
		t.Fatal(err)
	}
	if err := a.FijarPerfil(e.tokAna, e.perfil); err != nil {
		t.Fatal(err)
	}
	e.srv = httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(e.srv.Close)
	e.cli = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return e
}

// get hace GET con la cookie dada (vacía = sin sesión) y devuelve estado, Location y cuerpo.
func (e *entorno45) get(t *testing.T, ruta, token string) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+ruta, nil)
	if token != "" {
		req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	}
	r, err := e.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header.Get("Location"), string(b)
}

// cambiar hace POST /cuenta/clave con el origen dado ("" = el propio servidor).
func (e *entorno45) cambiar(t *testing.T, token, origen string, actual, nueva, repetir string) (*http.Response, string) {
	t.Helper()
	if origen == "" {
		origen = e.srv.URL
	}
	f := url.Values{"actual": {actual}, "nueva": {nueva}, "repetir": {repetir}}
	req, _ := http.NewRequest("POST", e.srv.URL+"/cuenta/clave", strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origen)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	r, err := e.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r, string(b)
}

func (e *entorno45) sirveClave(clave string) bool {
	_, ok := e.a.VerificarCuenta("ana45", clave)
	return ok
}

// etiqueta45 devuelve el tag <input ...> que contiene name="nombre".
func etiqueta45(html, nombre string) string {
	i := strings.Index(html, `name="`+nombre+`"`)
	if i < 0 {
		return ""
	}
	ini := strings.LastIndex(html[:i], "<")
	fin := strings.Index(html[i:], ">")
	if ini < 0 || fin < 0 {
		return ""
	}
	return html[ini : i+fin+1]
}

// CA-1: GET /cuenta muestra usuario, rol, casillas disabled y formulario; sin sesión redirige.
func TestCuentaMuestraDatosYFormulario(t *testing.T) {
	e := nuevoEntorno45(t)
	casos := []struct {
		token, usuario, rol string
		marcadas            map[string]bool
	}{
		{e.tokAna, "ana45", "usuario", map[string]bool{"administrar": false, "solicitar": true, "auto_aprobar": false}},
		{e.tokBeto, "beto45", "admin", map[string]bool{"administrar": true, "solicitar": true, "auto_aprobar": true}},
	}
	for _, c := range casos {
		estado, _, html := e.get(t, "/cuenta", c.token)
		if estado != http.StatusOK {
			t.Fatalf("%s: estado %d", c.usuario, estado)
		}
		if !strings.Contains(html, c.usuario) || !strings.Contains(html, c.rol) {
			t.Errorf("%s: falta usuario o rol %q", c.usuario, c.rol)
		}
		for nombre, marcada := range c.marcadas {
			tag := etiqueta45(html, nombre)
			if tag == "" {
				t.Errorf("%s: falta la casilla %s", c.usuario, nombre)
				continue
			}
			if !strings.Contains(tag, "disabled") {
				t.Errorf("%s: casilla %s no está disabled: %s", c.usuario, nombre, tag)
			}
			if strings.Contains(tag, "checked") != marcada {
				t.Errorf("%s: casilla %s marcada=%t esperado %t: %s", c.usuario, nombre, strings.Contains(tag, "checked"), marcada, tag)
			}
		}
		if !strings.Contains(html, "/cuenta/clave") || !strings.Contains(strings.ToLower(html), `method="post"`) {
			t.Errorf("%s: falta el formulario POST a /cuenta/clave", c.usuario)
		}
		for _, campo := range []string{"actual", "nueva", "repetir"} {
			if etiqueta45(html, campo) == "" {
				t.Errorf("%s: falta el campo %s", c.usuario, campo)
			}
		}
	}
	estado, loc, _ := e.get(t, "/cuenta", "")
	if estado != http.StatusSeeOther || loc != "/login" {
		t.Errorf("sin sesión: %d -> %q", estado, loc)
	}
}

// CA-2: sin mismo origen, 403 y no cambia nada.
func TestCuentaClaveOtroOrigen403(t *testing.T) {
	e := nuevoEntorno45(t)
	r, _ := e.cambiar(t, e.tokAna, "http://otro.example", "claveanterior", "nuevaclave1", "nuevaclave1")
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("estado %d, esperado 403", r.StatusCode)
	}
	if !e.sirveClave("claveanterior") || e.sirveClave("nuevaclave1") {
		t.Error("la contraseña no debía cambiar")
	}
	if !e.a.Valida(e.tokAna) {
		t.Error("la sesión debía seguir válida")
	}
}

// CA-3: cambio correcto con rotación de sesiones y perfil conservado.
func TestCuentaClaveCambioCorrecto(t *testing.T) {
	e := nuevoEntorno45(t)
	r, _ := e.cambiar(t, e.tokAna, "", "claveanterior", "nuevaclave1", "nuevaclave1")
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/cuenta" {
		t.Fatalf("obtenido %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
	var nueva string
	for _, c := range r.Cookies() {
		if c.Name == cookieSesion && c.Value != "" {
			nueva = c.Value
		}
	}
	if nueva == "" || nueva == e.tokAna || nueva == e.tokAna2 {
		t.Fatalf("falta cookie de sesión nueva: %q", nueva)
	}
	if !e.sirveClave("nuevaclave1") || e.sirveClave("claveanterior") {
		t.Error("el login debe funcionar con la nueva y fallar con la anterior")
	}
	if e.a.Valida(e.tokAna2) || e.a.Valida(e.tokAna) {
		t.Error("las sesiones previas de la cuenta debían cerrarse")
	}
	if estado, loc, _ := e.get(t, "/cuenta", e.tokAna2); estado != http.StatusSeeOther || loc != "/login" {
		t.Errorf("la segunda sesión previa aún da acceso: %d -> %q", estado, loc)
	}
	if estado, _, _ := e.get(t, "/cuenta", nueva); estado != http.StatusOK {
		t.Errorf("con la cookie nueva: %d", estado)
	}
	if _, perfil, ok := e.a.Sesion(nueva); !ok || perfil != e.perfil {
		t.Errorf("perfil activo %d (ok=%t), esperado %d", perfil, ok, e.perfil)
	}
	if !e.a.Valida(e.tokBeto) {
		t.Error("la sesión de otra cuenta debía seguir válida")
	}
}

// CA-4: nueva corta o distinta de repetir da 400 con mensaje y no cambia nada.
func TestCuentaClaveNuevaInvalida400(t *testing.T) {
	e := nuevoEntorno45(t)
	casos := []struct{ nombre, nueva, repetir string }{
		{"siete caracteres", "abcdefg", "abcdefg"},
		{"no coincide", "nuevaclave1", "nuevaclave2"},
	}
	for _, c := range casos {
		r, cuerpo := e.cambiar(t, e.tokAna, "", "claveanterior", c.nueva, c.repetir)
		if r.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: estado %d, esperado 400", c.nombre, r.StatusCode)
		}
		if strings.TrimSpace(cuerpo) == "" {
			t.Errorf("%s: falta mensaje visible", c.nombre)
		}
		if !e.sirveClave("claveanterior") || e.sirveClave(c.nueva) {
			t.Errorf("%s: la contraseña no debía cambiar", c.nombre)
		}
		if !e.a.Valida(e.tokAna) {
			t.Errorf("%s: la sesión debía seguir válida", c.nombre)
		}
	}
}

// CA-5: actual incorrecta da 400 y cuenta contra el límite por IP; superado, misma respuesta que el login.
func TestCuentaClaveActualIncorrectaYLimite(t *testing.T) {
	e := nuevoEntorno45(t)
	for i := 0; i < 5; i++ {
		r, cuerpo := e.cambiar(t, e.tokAna, "", "mala", "nuevaclave1", "nuevaclave1")
		if r.StatusCode != http.StatusBadRequest {
			t.Fatalf("intento %d: estado %d, esperado 400", i+1, r.StatusCode)
		}
		if strings.TrimSpace(cuerpo) == "" {
			t.Fatalf("intento %d: falta mensaje visible", i+1)
		}
		if !e.sirveClave("claveanterior") || !e.a.Valida(e.tokAna) {
			t.Fatalf("intento %d: no debía cambiar nada", i+1)
		}
	}
	r, _ := e.cambiar(t, e.tokAna, "", "claveanterior", "nuevaclave1", "nuevaclave1")
	if r.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("superado el límite: estado %d, esperado 429", r.StatusCode)
	}
	if !e.sirveClave("claveanterior") || e.sirveClave("nuevaclave1") {
		t.Error("superado el límite la contraseña no debía cambiar")
	}
}
