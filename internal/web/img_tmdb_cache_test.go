package web

import (
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

type entornoImg struct {
	srv     *httptest.Server
	ck      *http.Cookie // user account without Administrar or Solicitar
	dirImg  string
	peticio *atomic.Int32
	falla   *atomic.Bool
}

// cuerpoImg is what the fake TMDB serves for a route.
func cuerpoImg(ruta string) string { return "IMG:" + ruta }

func nuevoEntornoImg(t *testing.T, conTMDB, conDir bool) *entornoImg {
	t.Helper()
	e := &entornoImg{peticio: &atomic.Int32{}, falla: &atomic.Bool{}}
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.peticio.Add(1)
		if e.falla.Load() {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		io.WriteString(w, cuerpoImg(r.URL.Path))
	}))
	t.Cleanup(fake.Close)

	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "luis1", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	tok, err := a.NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	e.ck = &http.Cookie{Name: cookieSesion, Value: tok}
	e.dirImg = t.TempDir()
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, ClaveHMAC: claveTest}
	if conDir {
		d.DirImg = e.dirImg
	}
	if conTMDB {
		d.TMDB = &meta.Cliente{Base: fake.URL, BaseImg: fake.URL, Clave: "C", Idioma: "es-MX", HTTP: fake.Client()}
	}
	e.srv = httptest.NewServer(NuevoRouter(d))
	t.Cleanup(e.srv.Close)
	return e
}

// archivosTmdb lists the regular files under <DirImg>/tmdb.
func (e *entornoImg) archivosTmdb(t *testing.T) []string {
	t.Helper()
	var res []string
	filepath.WalkDir(filepath.Join(e.dirImg, "tmdb"), func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			res = append(res, p)
		}
		return nil
	})
	return res
}

// The first request downloads and caches; the second comes from disk.
func TestAceptacionCacheEnDisco(t *testing.T) {
	casos := []struct{ tam, archivo, tipo string }{
		{"w185", "a_b-1.jpg", "image/jpeg"},
		{"w342", "abc.png", "image/png"},
		{"w500", "Zz9.jpg", "image/jpeg"},
		{"w780", "x.png", "image/png"},
		{"w1280", "fondo.jpg", "image/jpeg"},
	}
	for _, c := range casos {
		t.Run(c.tam, func(t *testing.T) {
			e := nuevoEntornoImg(t, true, true)
			u := e.srv.URL + "/solicitar/img/" + c.tam + "/" + c.archivo
			quiere := cuerpoImg("/" + c.tam + "/" + c.archivo)
			for i := 1; i <= 2; i++ {
				r, b := pedir(t, u, e.ck, "")
				if r.StatusCode != 200 || b != quiere {
					t.Fatalf("request %d: %d %q", i, r.StatusCode, b)
				}
				if r.Header.Get("Content-Type") != c.tipo {
					t.Errorf("Content-Type %q", r.Header.Get("Content-Type"))
				}
				if r.Header.Get("Cache-Control") != "private, max-age=604800" {
					t.Errorf("Cache-Control %q", r.Header.Get("Cache-Control"))
				}
				if n := e.peticio.Load(); n != 1 {
					t.Fatalf("after request %d the fake received %d requests, want 1", i, n)
				}
			}
			if b, err := os.ReadFile(filepath.Join(e.dirImg, "tmdb", c.tam, c.archivo)); err != nil || string(b) != quiere {
				t.Errorf("cached file: %v %q", err, b)
			}
		})
	}
}

// Invalid inputs give 404 without network or files; nil TMDB / empty DirImg give 404; a TMDB error gives 502.
func TestAceptacionImagenTMDBRechazos(t *testing.T) {
	invalidas := []string{
		"w342/a..b.jpg",
		"w342/..%2Fx.jpg",
		"w342/a%2Fb.jpg",
		"w342/abc.gif",
		"w342/abc.jpeg",
		"w342/abc",
		"w342/" + strings.Repeat("a", 65) + ".jpg",
		"w999/abc.jpg",
		"original/abc.jpg",
	}
	e := nuevoEntornoImg(t, true, true)
	for _, p := range invalidas {
		if r, _ := pedir(t, e.srv.URL+"/solicitar/img/"+p, e.ck, ""); r.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", p, r.StatusCode)
		}
	}
	if n := e.peticio.Load(); n != 0 {
		t.Errorf("the fake received %d requests", n)
	}
	if fs := e.archivosTmdb(t); len(fs) != 0 {
		t.Errorf("files created: %v", fs)
	}

	for _, v := range []struct {
		nombre         string
		tmdb, dirNoVac bool
	}{{"TMDB nil", false, true}, {"DirImg vacío", true, false}} {
		ev := nuevoEntornoImg(t, v.tmdb, v.dirNoVac)
		if r, _ := pedir(t, ev.srv.URL+"/solicitar/img/w342/abc.jpg", ev.ck, ""); r.StatusCode != 404 {
			t.Errorf("%s: %d, want 404", v.nombre, r.StatusCode)
		}
	}

	ee := nuevoEntornoImg(t, true, true)
	ee.falla.Store(true)
	if r, _ := pedir(t, ee.srv.URL+"/solicitar/img/w342/abc.jpg", ee.ck, ""); r.StatusCode != 502 {
		t.Errorf("TMDB with error: %d, want 502", r.StatusCode)
	}
	if fs := ee.archivosTmdb(t); len(fs) != 0 {
		t.Errorf("files remained after the error: %v", fs)
	}
}

// Without a session it redirects to /login; with a session and no permissions it answers 200.
func TestAceptacionSesion(t *testing.T) {
	e := nuevoEntornoImg(t, true, true)
	u := e.srv.URL + "/solicitar/img/w342/abc.jpg"
	if r, _ := pedir(t, u, nil, ""); r.Request.URL.Path != "/login" {
		t.Errorf("without a session it must redirect to /login, ended at %s", r.Request.URL.Path)
	}
	if r, _ := pedir(t, u, e.ck, ""); r.StatusCode != 200 {
		t.Errorf("user account without permissions: %d", r.StatusCode)
	}
}

// Simultaneous requests for the same uncached file give 200 with the correct bytes and a single file.
func TestAceptacionConcurrencia(t *testing.T) {
	e := nuevoEntornoImg(t, true, true)
	u := e.srv.URL + "/solicitar/img/w500/conc.jpg"
	quiere := cuerpoImg("/w500/conc.jpg")
	const n = 10
	errs := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			req, _ := http.NewRequest("GET", u, nil)
			req.AddCookie(e.ck)
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				errs[i] = err.Error()
				return
			}
			defer r.Body.Close()
			b, _ := io.ReadAll(r.Body)
			if r.StatusCode != 200 || string(b) != quiere {
				errs[i] = r.Status + " " + string(b)
			}
		}(i)
	}
	wg.Wait()
	for i, m := range errs {
		if m != "" {
			t.Errorf("request %d: %s", i, m)
		}
	}
	fs := e.archivosTmdb(t)
	if len(fs) != 1 || filepath.Base(fs[0]) != "conc.jpg" {
		t.Fatalf("cached files: %v", fs)
	}
	if b, _ := os.ReadFile(fs[0]); string(b) != quiere {
		t.Errorf("corrupt file: %q", b)
	}
}
