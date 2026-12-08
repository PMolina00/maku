package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

type entornoP41 struct {
	srv                   *httptest.Server
	a                     *auth.Auth
	cookie                *http.Cookie
	token                 string
	propio, propio2, otro int64
}

func nuevoEntornoP41(t *testing.T) *entornoP41 {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p41.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	a := auth.Nuevo("", st)
	ida, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	idb, err := st.CrearCuenta(store.Cuenta{Usuario: "beto", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	e := &entornoP41{a: a}
	for _, p := range []struct {
		cuenta int64
		nombre string
		dst    *int64
	}{{ida, "Anita Uno", &e.propio}, {ida, "Anita Dos", &e.propio2}, {idb, "Betito Ajeno", &e.otro}} {
		if *p.dst, err = st.CrearPerfil(p.cuenta, p.nombre, "#abcdef"); err != nil {
			t.Fatal(err)
		}
	}
	e.token, err = a.NuevaSesionDe(ida)
	if err != nil {
		t.Fatal(err)
	}
	e.cookie = &http.Cookie{Name: cookieSesion, Value: e.token}
	e.srv = httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(e.srv.Close)
	return e
}

func (e *entornoP41) peticion(t *testing.T, metodo, ruta, origen string, datos url.Values) (int, http.Header, string) {
	t.Helper()
	var cuerpo io.Reader
	if datos != nil {
		cuerpo = strings.NewReader(datos.Encode())
	}
	req, _ := http.NewRequest(metodo, e.srv.URL+ruta, cuerpo)
	if datos != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if origen != "" {
		req.Header.Set("Origin", origen)
	}
	req.AddCookie(e.cookie)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header, string(b)
}

func (e *entornoP41) perfilActivo(t *testing.T) int64 {
	t.Helper()
	_, perfil, ok := e.a.Sesion(e.token)
	if !ok {
		t.Fatal("la sesión dejó de ser válida")
	}
	return perfil
}

// CA-3
func TestAceptacionP41CA3PantallaPerfiles(t *testing.T) {
	e := nuevoEntornoP41(t)
	estado, _, cuerpo := e.peticion(t, "GET", "/perfiles", "", nil)
	if estado != http.StatusOK {
		t.Fatalf("estado %d, quería 200", estado)
	}
	for _, s := range []string{"¿Quién mira?", "Anita Uno", "Anita Dos"} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("el HTML no contiene %q", s)
		}
	}
	if strings.Contains(cuerpo, "Betito Ajeno") {
		t.Error("el HTML muestra un perfil de otra cuenta")
	}
}

// CA-4
func TestAceptacionP41CA4ElegirPerfil(t *testing.T) {
	e := nuevoEntornoP41(t)
	estado, cab, _ := e.peticion(t, "POST", "/perfiles/elegir", e.srv.URL,
		url.Values{"perfil": {strconv.FormatInt(e.propio2, 10)}})
	if estado != http.StatusSeeOther || cab.Get("Location") != "/" {
		t.Errorf("estado %d Location %q, quería 303 y /", estado, cab.Get("Location"))
	}
	if got := e.perfilActivo(t); got != e.propio2 {
		t.Errorf("perfil activo %d, quería %d", got, e.propio2)
	}
}

// CA-5
func TestAceptacionP41CA5ElegirRechazado(t *testing.T) {
	casos := []struct {
		nombre string
		origen func(e *entornoP41) string
		perfil func(e *entornoP41) int64
	}{
		{"perfil de otra cuenta", func(e *entornoP41) string { return e.srv.URL }, func(e *entornoP41) int64 { return e.otro }},
		{"sin mismo origen", func(*entornoP41) string { return "http://otro.example" }, func(e *entornoP41) int64 { return e.propio2 }},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			e := nuevoEntornoP41(t)
			if err := e.a.FijarPerfil(e.token, e.propio); err != nil {
				t.Fatal(err)
			}
			estado, _, _ := e.peticion(t, "POST", "/perfiles/elegir", c.origen(e),
				url.Values{"perfil": {strconv.FormatInt(c.perfil(e), 10)}})
			if estado != http.StatusForbidden {
				t.Errorf("estado %d, quería 403", estado)
			}
			if got := e.perfilActivo(t); got != e.propio {
				t.Errorf("perfil activo %d, quería %d", got, e.propio)
			}
		})
	}
}
