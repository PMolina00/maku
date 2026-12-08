package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

var claveTest = []byte("0123456789abcdef0123456789abcdef")

// entornoFile crea raíz con "video.mkv" (0123456789), un store, y devuelve servidor, cookie de sesión y la raíz.
func entornoFile(t *testing.T) (*httptest.Server, *http.Cookie, string, *store.Store) {
	t.Helper()
	raiz := t.TempDir()
	if err := os.WriteFile(filepath.Join(raiz, "video.mkv"), []byte("0123456789"), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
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
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{raiz}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)
	return srv, &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}, raiz, st
}

func pedir(t *testing.T, url string, ck *http.Cookie, rango string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if ck != nil {
		req.AddCookie(ck)
	}
	if rango != "" {
		req.Header.Set("Range", rango)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r, string(b)
}

func insertar(t *testing.T, st *store.Store, ruta string) int64 {
	t.Helper()
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: ruta})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "P"})
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.InsertarFile(store.File{TitleID: tit, Path: ruta})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestFileConSesionYRange(t *testing.T) {
	srv, ck, raiz, st := entornoFile(t)
	u := fmt.Sprintf("%s/file/%d", srv.URL, insertar(t, st, filepath.Join(raiz, "video.mkv")))
	if r, b := pedir(t, u, ck, ""); r.StatusCode != 200 || b != "0123456789" || r.Header.Get("Content-Type") != "video/x-matroska" {
		t.Fatalf("completo: %d %q %q", r.StatusCode, b, r.Header.Get("Content-Type"))
	}
	if r, b := pedir(t, u, ck, "bytes=2-5"); r.StatusCode != 206 || b != "2345" || r.Header.Get("Content-Range") != "bytes 2-5/10" {
		t.Fatalf("rango: %d %q %q", r.StatusCode, b, r.Header.Get("Content-Range"))
	}
}

func TestFileConTokenFirmado(t *testing.T) {
	srv, _, raiz, st := entornoFile(t)
	id := insertar(t, st, filepath.Join(raiz, "video.mkv"))
	admin, _, err := st.CuentaPorUsuario("admin")
	if err != nil {
		t.Fatal(err)
	}
	u := fmt.Sprintf("%s/file/%d", srv.URL, id)
	ahora := time.Now()
	rec := recursoExterno(id, admin.ID)
	casos := []struct {
		nombre, consulta string
		quiere           int
	}{
		{"válido", enlaceExterno(claveTest, id, admin.ID, ahora.Add(time.Hour))[len(fmt.Sprintf("/file/%d", id)):], 200},
		{"caducado", fmt.Sprintf("?c=%d&t=%s", admin.ID, auth.Firmar(claveTest, rec, ahora.Add(-time.Hour))), 401},
		{"manipulado", fmt.Sprintf("?c=%d&t=%sx", admin.ID, auth.Firmar(claveTest, rec, ahora.Add(time.Hour))), 401},
		{"otro id", fmt.Sprintf("?c=%d&t=%s", admin.ID, auth.Firmar(claveTest, recursoExterno(999, admin.ID), ahora.Add(time.Hour))), 401},
		{"otra cuenta", fmt.Sprintf("?c=%d&t=%s", admin.ID+1, auth.Firmar(claveTest, rec, ahora.Add(time.Hour))), 401},
		{"formato antiguo sin cuenta", "?t=" + auth.Firmar(claveTest, fmt.Sprintf("/file/%d", id), ahora.Add(time.Hour)), 401},
		{"sin token", "", 401},
	}
	for _, c := range casos {
		if r, _ := pedir(t, u+c.consulta, nil, ""); r.StatusCode != c.quiere {
			t.Errorf("%s: obtenido %d, se esperaba %d", c.nombre, r.StatusCode, c.quiere)
		}
	}
}

// Un enlace externo deja de valer en cuanto su cuenta se desactiva (y vuelve a valer si se reactiva antes de caducar).
func TestFileTokenCuentaDesactivada(t *testing.T) {
	srv, _, raiz, st := entornoFile(t)
	id := insertar(t, st, filepath.Join(raiz, "video.mkv"))
	cid, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	u := srv.URL + enlaceExterno(claveTest, id, cid, time.Now().Add(time.Hour))
	if r, _ := pedir(t, u, nil, ""); r.StatusCode != 200 {
		t.Fatalf("cuenta activa: %d", r.StatusCode)
	}
	c, _, _ := st.CuentaPorID(cid)
	c.Activa = false
	if err := st.ActualizarCuenta(c); err != nil {
		t.Fatal(err)
	}
	if r, _ := pedir(t, u, nil, ""); r.StatusCode != 401 {
		t.Errorf("cuenta desactivada: %d, se esperaba 401", r.StatusCode)
	}
}

func TestFileFueraDeRaicesYSymlink(t *testing.T) {
	srv, ck, raiz, st := entornoFile(t)
	fuera := filepath.Join(t.TempDir(), "secreto.mkv")
	if err := os.WriteFile(fuera, []byte("secreto"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r, _ := pedir(t, fmt.Sprintf("%s/file/%d", srv.URL, insertar(t, st, fuera)), ck, ""); r.StatusCode != 404 {
		t.Fatalf("fuera de raíz: %d", r.StatusCode)
	}
	if r, _ := pedir(t, fmt.Sprintf("%s/file/%d", srv.URL, insertar(t, st, raiz)), ck, ""); r.StatusCode != 404 {
		t.Fatalf("directorio: %d", r.StatusCode)
	}
	enlace := filepath.Join(raiz, "enlace.mkv")
	if err := os.Symlink(fuera, enlace); err != nil {
		t.Skipf("no se pueden crear symlinks: %v", err)
	}
	if r, _ := pedir(t, fmt.Sprintf("%s/file/%d", srv.URL, insertar(t, st, enlace)), ck, ""); r.StatusCode != 404 {
		t.Fatalf("symlink hacia fuera: %d", r.StatusCode)
	}
}

func TestFileIDInexistenteONoNumerico(t *testing.T) {
	srv, ck, _, _ := entornoFile(t)
	for _, id := range []string{"12345", "abc"} {
		if r, _ := pedir(t, srv.URL+"/file/"+id, ck, ""); r.StatusCode != 404 {
			t.Errorf("id %s: %d", id, r.StatusCode)
		}
	}
}
