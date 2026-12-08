package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// entornoP48 tiene dos cuentas (ana y beto) y un servidor real con el router.
type entornoP48 struct {
	srv  *httptest.Server
	st   *store.Store
	a    *auth.Auth
	ana  int64
	beto int64
	tok  string // sesión de ana
	cli  *http.Client
}

func nuevoEntornoP48(t *testing.T) *entornoP48 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p48.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	a := auth.Nuevo("", st)
	ana, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	beto, err := st.CrearCuenta(store.Cuenta{Usuario: "beto", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := a.NuevaSesionDe(ana)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return &entornoP48{srv: srv, st: st, a: a, ana: ana, beto: beto, tok: tok, cli: cli}
}

// perfil crea un perfil en la cuenta y devuelve su id.
func (e *entornoP48) perfil(t *testing.T, cuenta int64, nombre, color string) int64 {
	t.Helper()
	id, err := e.st.CrearPerfil(cuenta, nombre, color)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (e *entornoP48) perfiles(t *testing.T, cuenta int64) []store.Perfil {
	t.Helper()
	ps, err := e.st.PerfilesDe(cuenta)
	if err != nil {
		t.Fatal(err)
	}
	return ps
}

// pedir hace una petición con la sesión de ana; cabeceras extra en pares clave, valor.
func (e *entornoP48) pedir(t *testing.T, metodo, ruta string, form url.Values, cabeceras ...string) (int, string, http.Header) {
	t.Helper()
	var cuerpo io.Reader
	if form != nil {
		cuerpo = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(metodo, e.srv.URL+ruta, cuerpo)
	if err != nil {
		t.Fatal(err)
	}
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for i := 0; i+1 < len(cabeceras); i += 2 {
		req.Header.Set(cabeceras[i], cabeceras[i+1])
	}
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: e.tok})
	r, err := e.cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b), r.Header
}

func nombresP48(ps []store.Perfil) string {
	var s []string
	for _, p := range ps {
		s = append(s, fmt.Sprintf("%d:%s:%s", p.ID, p.Nombre, p.Color))
	}
	return strings.Join(s, "|")
}

// CA-1: la página lista los perfiles propios con sus formularios y ninguno ajeno.
func TestAdministrarPerfilesListaCA1(t *testing.T) {
	e := nuevoEntornoP48(t)
	p2 := e.perfil(t, e.ana, "Peque", "#123456")
	ajeno := e.perfil(t, e.beto, "Zoilo", "#abcdef")
	propios := e.perfiles(t, e.ana)
	if len(propios) != 2 {
		t.Fatalf("preparación: %d perfiles", len(propios))
	}

	estado, html, _ := e.pedir(t, "GET", "/perfiles/administrar", nil)
	if estado != http.StatusOK {
		t.Fatalf("estado %d, quería 200", estado)
	}
	for _, p := range propios {
		for _, accion := range []string{"editar", "borrar"} {
			if want := fmt.Sprintf(`action="/perfiles/%d/%s"`, p.ID, accion); strings.Count(html, want) != 1 {
				t.Errorf("falta (una vez) %s", want)
			}
		}
		if !strings.Contains(html, `value="`+p.Nombre+`"`) {
			t.Errorf("falta el nombre actual %q en un campo", p.Nombre)
		}
	}
	if !strings.Contains(html, `value="#123456"`) {
		t.Errorf("falta el color actual del perfil %d", p2)
	}
	if !strings.Contains(html, `action="/perfiles/crear"`) {
		t.Error("falta el formulario de crear")
	}
	if !strings.Contains(html, `name="nombre"`) || !strings.Contains(html, `name="color"`) {
		t.Error("faltan los campos nombre y color")
	}
	if strings.Contains(html, "Zoilo") || strings.Contains(html, "#abcdef") ||
		strings.Contains(html, fmt.Sprintf("/perfiles/%d/", ajeno)) {
		t.Error("aparece un perfil de otra cuenta")
	}
}

// CA-2: crear, editar y borrar con mismo origen responden 303 y aplican el cambio.
func TestAdministrarPerfilesAccionesCA2(t *testing.T) {
	e := nuevoEntornoP48(t)
	editable := e.perfil(t, e.ana, "Viejo", "#000000")
	borrable := e.perfil(t, e.ana, "Sobra", "#111111")
	const volver = "/perfiles/administrar"

	estado, _, h := e.pedir(t, "POST", "/perfiles/crear", url.Values{"nombre": {"Tío"}, "color": {"#ff0000"}})
	if estado != http.StatusSeeOther || h.Get("Location") != volver {
		t.Errorf("crear: %d Location %q", estado, h.Get("Location"))
	}
	creado := false
	for _, p := range e.perfiles(t, e.ana) {
		if p.Nombre == "Tío" && p.Color == "#ff0000" {
			creado = true
		}
	}
	if !creado {
		t.Error("crear: no existe el perfil Tío #ff0000")
	}

	estado, _, h = e.pedir(t, "POST", fmt.Sprintf("/perfiles/%d/editar", editable), url.Values{"nombre": {"Abu"}, "color": {"#00ff00"}})
	if estado != http.StatusSeeOther || h.Get("Location") != volver {
		t.Errorf("editar: %d Location %q", estado, h.Get("Location"))
	}
	if p, ok, _ := e.st.PerfilDe(editable); !ok || p.Nombre != "Abu" || p.Color != "#00ff00" {
		t.Errorf("editar: perfil %+v", p)
	}

	estado, _, h = e.pedir(t, "POST", fmt.Sprintf("/perfiles/%d/borrar", borrable), url.Values{})
	if estado != http.StatusSeeOther || h.Get("Location") != volver {
		t.Errorf("borrar: %d Location %q", estado, h.Get("Location"))
	}
	if _, ok, _ := e.st.PerfilDe(borrable); ok {
		t.Error("borrar: el perfil sigue existiendo")
	}
}

// CA-3: Origin ajeno en los tres POST, y perfil de otra cuenta en editar y borrar, dan 403 sin cambios.
func TestAdministrarPerfilesRechazosCA3(t *testing.T) {
	e := nuevoEntornoP48(t)
	propio := e.perfil(t, e.ana, "Propio", "#222222")
	ajeno := e.perfil(t, e.beto, "Ajeno", "#333333")
	antesAna, antesBeto := nombresP48(e.perfiles(t, e.ana)), nombresP48(e.perfiles(t, e.beto))

	casos := []struct {
		nombre   string
		ruta     string
		form     url.Values
		cabecera []string
	}{
		{"crear origen ajeno", "/perfiles/crear", url.Values{"nombre": {"Nuevo"}, "color": {"#444444"}}, []string{"Origin", "http://otro.example"}},
		{"editar origen ajeno", fmt.Sprintf("/perfiles/%d/editar", propio), url.Values{"nombre": {"Cambiado"}, "color": {"#444444"}}, []string{"Origin", "http://otro.example"}},
		{"borrar origen ajeno", fmt.Sprintf("/perfiles/%d/borrar", propio), url.Values{}, []string{"Origin", "http://otro.example"}},
		{"editar perfil ajeno", fmt.Sprintf("/perfiles/%d/editar", ajeno), url.Values{"nombre": {"Robado"}, "color": {"#444444"}}, nil},
		{"borrar perfil ajeno", fmt.Sprintf("/perfiles/%d/borrar", ajeno), url.Values{}, nil},
	}
	for _, c := range casos {
		estado, _, _ := e.pedir(t, "POST", c.ruta, c.form, c.cabecera...)
		if estado != http.StatusForbidden {
			t.Errorf("%s: estado %d, quería 403", c.nombre, estado)
		}
	}
	if got := nombresP48(e.perfiles(t, e.ana)); got != antesAna {
		t.Errorf("perfiles de ana cambiaron: %s -> %s", antesAna, got)
	}
	if got := nombresP48(e.perfiles(t, e.beto)); got != antesBeto {
		t.Errorf("perfiles de beto cambiaron: %s -> %s", antesBeto, got)
	}
}

// CA-4: errores del store dan 400 con la página, un mensaje y sin cambios.
func TestAdministrarPerfilesErroresCA4(t *testing.T) {
	// cada caso prepara su propia cuenta de ana con `extra` perfiles más el inicial "ana".
	casos := []struct {
		nombre string
		extra  int
		accion func(e *entornoP48, otro int64) (string, url.Values)
	}{
		{"crear nombre vacío", 1, func(e *entornoP48, otro int64) (string, url.Values) {
			return "/perfiles/crear", url.Values{"nombre": {""}, "color": {"#010101"}}
		}},
		{"editar nombre vacío", 1, func(e *entornoP48, otro int64) (string, url.Values) {
			return fmt.Sprintf("/perfiles/%d/editar", otro), url.Values{"nombre": {""}, "color": {"#010101"}}
		}},
		{"crear nombre repetido", 1, func(e *entornoP48, otro int64) (string, url.Values) {
			return "/perfiles/crear", url.Values{"nombre": {"ana"}, "color": {"#010101"}}
		}},
		{"editar nombre repetido", 1, func(e *entornoP48, otro int64) (string, url.Values) {
			return fmt.Sprintf("/perfiles/%d/editar", otro), url.Values{"nombre": {"ana"}, "color": {"#010101"}}
		}},
		{"crear séptimo", 5, func(e *entornoP48, otro int64) (string, url.Values) {
			return "/perfiles/crear", url.Values{"nombre": {"Séptimo"}, "color": {"#010101"}}
		}},
		{"borrar el único", 0, func(e *entornoP48, otro int64) (string, url.Values) {
			return fmt.Sprintf("/perfiles/%d/borrar", otro), url.Values{}
		}},
	}
	for _, c := range casos {
		e := nuevoEntornoP48(t)
		var otro int64
		for i := 0; i < c.extra; i++ {
			otro = e.perfil(t, e.ana, fmt.Sprintf("Extra%d", i), "#999999")
		}
		if c.extra == 0 {
			otro = e.perfiles(t, e.ana)[0].ID
		}
		antes := nombresP48(e.perfiles(t, e.ana))
		ruta, form := c.accion(e, otro)
		estado, html, _ := e.pedir(t, "POST", ruta, form)
		if estado != http.StatusBadRequest {
			t.Errorf("%s: estado %d, quería 400", c.nombre, estado)
			continue
		}
		if !strings.Contains(html, `action="/perfiles/crear"`) {
			t.Errorf("%s: la respuesta no es la página de administración", c.nombre)
		}
		if got := nombresP48(e.perfiles(t, e.ana)); got != antes {
			t.Errorf("%s: cambió el store: %s -> %s", c.nombre, antes, got)
		}
	}
}

// CA-5: borrar el perfil activo deja la sesión sin perfil; borrar otro la deja igual.
func TestAdministrarPerfilesBorrarActivoCA5(t *testing.T) {
	e := nuevoEntornoP48(t)
	A := e.perfiles(t, e.ana)[0].ID
	B := e.perfil(t, e.ana, "B", "#222222")
	C := e.perfil(t, e.ana, "C", "#333333")
	_ = C
	if err := e.a.FijarPerfil(e.tok, A); err != nil {
		t.Fatal(err)
	}

	// borrar B: A sigue activo.
	estado, _, _ := e.pedir(t, "POST", fmt.Sprintf("/perfiles/%d/borrar", B), url.Values{})
	if estado != http.StatusSeeOther {
		t.Fatalf("borrar B: estado %d", estado)
	}
	if _, perfil, ok := e.a.Sesion(e.tok); !ok || perfil != A {
		t.Fatalf("tras borrar B el perfil activo es %d, quería %d", perfil, A)
	}

	// quedan A y C; se agrega otro para que borrar A deje al menos dos perfiles.
	e.perfil(t, e.ana, "D", "#444444")

	// borrar A (activo): la sesión queda sin perfil y GET / lleva a /perfiles.
	estado, _, _ = e.pedir(t, "POST", fmt.Sprintf("/perfiles/%d/borrar", A), url.Values{})
	if estado != http.StatusSeeOther {
		t.Fatalf("borrar A: estado %d", estado)
	}
	if _, perfil, ok := e.a.Sesion(e.tok); !ok || perfil != 0 {
		t.Fatalf("tras borrar A el perfil activo es %d, quería 0", perfil)
	}
	estado, _, h := e.pedir(t, "GET", "/", nil)
	if estado < 300 || estado > 399 || h.Get("Location") != "/perfiles" {
		t.Errorf("GET /: %d Location %q, quería redirección a /perfiles", estado, h.Get("Location"))
	}
}
