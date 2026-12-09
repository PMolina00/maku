package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

type entornoPerfiles struct {
	srv           *httptest.Server
	ckA, ckB, ckO *http.Cookie
	fileID, title int64
}

// entornoDosPerfiles prepares admin (profile A), a second profile B of the same account and another account.
func entornoDosPerfiles(t *testing.T) entornoPerfiles {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tokA, _, err := a.NuevaSesion()
	if err != nil {
		t.Fatal(err)
	}
	admin, _, err := st.CuentaPorUsuario("admin")
	if err != nil {
		t.Fatal(err)
	}
	perfilB, err := st.CrearPerfil(admin.ID, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	tokB, err := a.NuevaSesionDe(admin.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.FijarPerfil(tokB, perfilB); err != nil {
		t.Fatal(err)
	}
	otra, err := st.CrearCuenta(store.Cuenta{Usuario: "otra", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	ps, err := st.PerfilesDe(otra)
	if err != nil || len(ps) == 0 {
		t.Fatalf("profiles of the other account: %v %v", ps, err)
	}
	tokO, err := a.NuevaSesionDe(otra)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.FijarPerfil(tokO, ps[0].ID); err != nil {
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
	f, err := st.InsertarFile(store.File{TitleID: tit, Path: "/r/a.mkv", Container: "matroska", Duration: 7440})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)
	ck := func(v string) *http.Cookie { return &http.Cookie{Name: cookieSesion, Value: v} }
	return entornoPerfiles{srv: srv, ckA: ck(tokA), ckB: ck(tokB), ckO: ck(tokO), fileID: f, title: tit}
}

func guardarPosicion(t *testing.T, e entornoPerfiles, ck *http.Cookie, pos int) {
	t.Helper()
	req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/progreso/%d", e.srv.URL, e.fileID),
		strings.NewReader(fmt.Sprintf(`{"posicion":%d,"duracion":7440}`, pos)))
	req.AddCookie(ck)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode > 299 {
		t.Fatalf("POST progress: %d", r.StatusCode)
	}
}

// Home and title page show progress only for the active profile that saved it.
func TestAceptacionProgresoPorPerfilEnInicioYFicha(t *testing.T) {
	e := entornoDosPerfiles(t)
	guardarPosicion(t, e, e.ckA, 120)
	ficha := fmt.Sprintf("%s/title/%d", e.srv.URL, e.title)
	casos := []struct {
		nombre string
		ck     *http.Cookie
		ve     bool
	}{{"A", e.ckA, true}, {"B", e.ckB, false}, {"otra cuenta", e.ckO, false}}
	for _, c := range casos {
		_, inicio := pedir(t, e.srv.URL+"/", c.ck, "")
		if got := strings.Contains(inicio, "Continue watching") && strings.Contains(inicio, fmt.Sprintf("/play/%d", e.fileID)); got != c.ve {
			t.Errorf("%s: home with Continue watching = %v, want %v", c.nombre, got, c.ve)
		}
		_, cuerpo := pedir(t, ficha, c.ck, "")
		if got := strings.Contains(cuerpo, "Resume ("); got != c.ve {
			t.Errorf("%s: title page with progress = %v, want %v", c.nombre, got, c.ve)
		}
	}
}

var reDataPos = regexp.MustCompile(`data-pos="([^"]*)"`)

// The player resumes at 120 s with A and starts from 0 with B.
func TestAceptacionReproductorRetomaPorPerfil(t *testing.T) {
	e := entornoDosPerfiles(t)
	guardarPosicion(t, e, e.ckA, 120)
	posDe := func(ck *http.Cookie) float64 {
		_, cuerpo := pedir(t, fmt.Sprintf("%s/play/%d", e.srv.URL, e.fileID), ck, "")
		m := reDataPos.FindStringSubmatch(cuerpo)
		if m == nil {
			t.Fatalf("the player has no data-pos")
		}
		if m[1] == "" {
			return 0
		}
		v, err := strconv.ParseFloat(m[1], 64)
		if err != nil {
			t.Fatalf("data-pos %q: %v", m[1], err)
		}
		return v
	}
	if p := posDe(e.ckA); p != 120 {
		t.Errorf("A: data-pos = %v, want 120", p)
	}
	if p := posDe(e.ckB); p != 0 {
		t.Errorf("B: data-pos = %v, want 0", p)
	}
}
