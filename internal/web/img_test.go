package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

func TestImg(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "5"), 0o750)
	os.WriteFile(filepath.Join(dir, "5", "poster.jpg"), []byte("JPEG"), 0o600)
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	ck := &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, ClaveHMAC: claveTest, DirImg: dir}))
	t.Cleanup(srv.Close)

	r, cuerpo := pedir(t, srv.URL+"/img/5/poster.jpg", ck, "")
	if r.StatusCode != 200 || cuerpo != "JPEG" || r.Header.Get("Cache-Control") != "private, max-age=86400" {
		t.Fatalf("with a session: %d %q %q", r.StatusCode, cuerpo, r.Header.Get("Cache-Control"))
	}
	for _, ruta := range []string{"/img/5/fondo.jpg", "/img/abc/poster.jpg", "/img/..%2f5/poster.jpg"} {
		if r, _ := pedir(t, srv.URL+ruta, ck, ""); r.StatusCode != 404 {
			t.Errorf("%s = %d, want 404", ruta, r.StatusCode)
		}
	}
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get(srv.URL + "/img/5/poster.jpg")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Fatalf("without a session it returned 200")
	}
}

func TestImgEpisodio(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "5", "ep"), 0o750)
	os.WriteFile(filepath.Join(dir, "5", "ep", "1x2.jpg"), []byte("STILL"), 0o600)
	os.WriteFile(filepath.Join(dir, "5", "ep", "x.jpg"), []byte("MAL"), 0o600)
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	ck := &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, ClaveHMAC: claveTest, DirImg: dir}))
	t.Cleanup(srv.Close)

	if r, c := pedir(t, srv.URL+"/img/5/ep/1x2.jpg", ck, ""); r.StatusCode != 200 || c != "STILL" {
		t.Fatalf("with a session: %d %q", r.StatusCode, c)
	}
	for _, ruta := range []string{"/img/5/ep/x.jpg", "/img/5/ep/1x2.png", "/img/5/ep/..%2fposter.jpg", "/img/5/ep/1x2.jpg.tmp", "/img/5/ep/9x9.jpg"} {
		if r, _ := pedir(t, srv.URL+ruta, ck, ""); r.StatusCode != 404 {
			t.Errorf("%s = %d, want 404", ruta, r.StatusCode)
		}
	}
	cl := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cl.Get(srv.URL + "/img/5/ep/1x2.jpg")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode == 200 {
		t.Fatalf("without a session it returned 200")
	}
}
