package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// entornoZ01a es el producto completo (router, base temporal, admin y un título sembrado).
type entornoZ01a struct {
	srv   *httptest.Server
	st    *store.Store
	title int64
	file  int64
}

func montarZ01a(t *testing.T) *entornoZ01a {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	if err := a.Sembrar(); err != nil {
		t.Fatal(err)
	}
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/r"})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Akira", Year: 1988})
	if err != nil {
		t.Fatal(err)
	}
	fid, err := st.InsertarFile(store.File{TitleID: tit, Path: "/r/a.mkv", Container: "matroska", Duration: 7440})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest,
	}))
	t.Cleanup(srv.Close)
	return &entornoZ01a{srv: srv, st: st, title: tit, file: fid}
}

// clienteZ01a es un actor: guarda sus cookies y no sigue redirecciones.
func clienteZ01a(t *testing.T) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// getZ01a hace GET y devuelve estado, Location y cuerpo.
func (e *entornoZ01a) getZ01a(t *testing.T, cli *http.Client, ruta string) (int, string, string) {
	t.Helper()
	r, err := cli.Get(e.srv.URL + ruta)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header.Get("Location"), string(b)
}

// postZ01a envía un formulario con Origin del mismo host y devuelve estado, Location y cuerpo.
func (e *entornoZ01a) postZ01a(t *testing.T, cli *http.Client, ruta string, datos url.Values) (int, string, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+ruta, strings.NewReader(datos.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", e.srv.URL)
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, r.Header.Get("Location"), string(b)
}

// entrarZ01a hace login por formulario y exige el 303 a "/" o "/perfiles".
func (e *entornoZ01a) entrarZ01a(t *testing.T, cli *http.Client, usuario, clave string) {
	t.Helper()
	est, loc, _ := e.postZ01a(t, cli, "/login", url.Values{"usuario": {usuario}, "clave": {clave}})
	if est != http.StatusSeeOther || (loc != "/" && loc != "/perfiles") {
		t.Fatalf("login de %s: %d -> %q, se esperaba 303 a / o /perfiles", usuario, est, loc)
	}
}

func TestRecorridoZ01a(t *testing.T) {
	e := montarZ01a(t)
	admin, sofi := clienteZ01a(t), clienteZ01a(t)

	e.entrarZ01a(t, admin, "admin", "secreto")
	est, loc, _ := e.postZ01a(t, admin, "/admin/usuarios", url.Values{
		"usuario": {"sofi"}, "clave": {"sofi1234"}, "rol": {"usuario"}, "solicitar": {"1"},
	})
	if est != http.StatusSeeOther || loc != "/admin/usuarios" {
		t.Fatalf("alta de sofi: %d -> %q, se esperaba 303 a /admin/usuarios", est, loc)
	}
	c, hay, err := e.st.CuentaPorUsuario("sofi")
	if err != nil || !hay {
		t.Fatalf("sofi no existe tras el alta: %v", err)
	}
	if c.AutoAprobar || !c.Solicitar {
		t.Fatalf("casillas de sofi incorrectas: %+v", c)
	}

	e.entrarZ01a(t, sofi, "sofi", "sofi1234")
	for _, ruta := range []string{"/admin", "/admin/usuarios"} {
		if est, loc, _ := e.getZ01a(t, sofi, ruta); est != http.StatusForbidden {
			t.Fatalf("GET %s como sofi: %d -> %q, se esperaba 403", ruta, est, loc)
		}
	}

	// Segundo perfil de sofi: crearlo, elegirlo, guardar progreso y agregar a Mi lista.
	perfs, err := e.st.PerfilesDe(c.ID)
	if err != nil || len(perfs) != 1 {
		t.Fatalf("sofi debía tener 1 perfil antes de crear otro: %v, %v", perfs, err)
	}
	est, loc, _ = e.postZ01a(t, sofi, "/perfiles/crear", url.Values{"nombre": {"Peques"}, "color": {"#e91e63"}})
	if est >= 400 {
		t.Fatalf("crear perfil: %d -> %q", est, loc)
	}
	if perfs, err = e.st.PerfilesDe(c.ID); err != nil || len(perfs) != 2 {
		t.Fatalf("sofi debía tener 2 perfiles: %v, %v", perfs, err)
	}
	primero, segundo := perfs[0].ID, perfs[1].ID
	elegir := func(id int64) {
		t.Helper()
		if est, loc, _ := e.postZ01a(t, sofi, "/perfiles/elegir", url.Values{"perfil": {strconv.FormatInt(id, 10)}}); est != http.StatusSeeOther {
			t.Fatalf("elegir perfil %d: %d -> %q, se esperaba 303", id, est, loc)
		}
	}
	// ve dice si el cliente ve el progreso (inicio) y la entrada en Mi lista (ficha).
	ve := func(cli *http.Client) (progreso, lista bool) {
		t.Helper()
		est, loc, inicio := e.getZ01a(t, cli, "/")
		if est != http.StatusOK {
			t.Fatalf("GET /: %d -> %q, se esperaba 200", est, loc)
		}
		ruta := "/title/" + strconv.FormatInt(e.title, 10)
		est, loc, ficha := e.getZ01a(t, cli, ruta)
		if est != http.StatusOK || !strings.Contains(ficha, "Akira") {
			t.Fatalf("GET %s: %d -> %q, se esperaba 200 con la ficha de Akira", ruta, est, loc)
		}
		return strings.Contains(inicio, "Continuar viendo") && strings.Contains(inicio, "/play/"+strconv.FormatInt(e.file, 10)),
			strings.Contains(ficha, `aria-pressed="true"`) && strings.Contains(ficha, "En mi lista")
	}
	elegir(segundo)
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/progreso/"+strconv.FormatInt(e.file, 10), strings.NewReader(`{"posicion":120,"duracion":7440}`))
	req.Header.Set("Origin", e.srv.URL)
	r, err := sofi.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode > 299 {
		t.Fatalf("guardar progreso: %d", r.StatusCode)
	}
	if est, loc, _ := e.postZ01a(t, sofi, "/title/"+strconv.FormatInt(e.title, 10)+"/lista", url.Values{}); est >= 400 {
		t.Fatalf("agregar a Mi lista: %d -> %q", est, loc)
	}
	if p, l := ve(sofi); !p || !l {
		t.Fatalf("sofi en su segundo perfil: progreso=%v lista=%v, se esperaba true true", p, l)
	}

	// Aislamiento: ni su primer perfil ni admin lo ven.
	elegir(primero)
	if p, l := ve(sofi); p || l {
		t.Errorf("primer perfil de sofi: progreso=%v lista=%v, se esperaba false false", p, l)
	}
	if p, l := ve(admin); p || l {
		t.Errorf("admin: progreso=%v lista=%v, se esperaba false false", p, l)
	}

	// CA-2: al desactivar a sofi, su siguiente petición redirige a /login.
	est, loc, _ = e.postZ01a(t, admin, "/admin/usuarios/"+strconv.FormatInt(c.ID, 10), url.Values{"rol": {"usuario"}})
	if est != http.StatusSeeOther {
		t.Fatalf("desactivar a sofi: %d -> %q, se esperaba 303", est, loc)
	}
	if est, loc, _ := e.getZ01a(t, sofi, "/"); est < 300 || est > 399 || !strings.HasPrefix(loc, "/login") {
		t.Fatalf("GET / de sofi desactivada: %d -> %q, se esperaba redirección a /login", est, loc)
	}
}
