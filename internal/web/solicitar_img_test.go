package web

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

func TestArchivoImgTMDB(t *testing.T) {
	casos := map[string]bool{
		"a_b-1.jpg": true, "X.png": true, "a.JPG": false, "a.jpg\n": false,
		".jpg": false, "a b.jpg": false, "a.jpg.png": false,
	}
	for n, ok := range casos {
		if archivoImgTMDB.MatchString(n) != ok {
			t.Errorf("%q: expected %v", n, ok)
		}
	}
}

// A slow download does not block cached images or those of other files, and has a limit.
func TestImgTMDBDescargaLentaNoBloquea(t *testing.T) {
	llego, liberar := make(chan string, 4), make(chan struct{})
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "colgada") { // never responds: the limit must cut it off
			<-r.Context().Done()
			return
		}
		if strings.Contains(r.URL.Path, "lenta") {
			llego <- r.URL.Path
			select {
			case <-liberar:
			case <-r.Context().Done():
				return
			}
		}
		io.WriteString(w, "IMG:"+r.URL.Path)
	}))
	t.Cleanup(fake.Close)
	var una sync.Once
	soltar := func() { una.Do(func() { close(liberar) }) }
	t.Cleanup(soltar)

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
	ck := &http.Cookie{Name: cookieSesion, Value: tok}
	dirImg := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dirImg, "tmdb", "w342"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirImg, "tmdb", "w342", "cache.jpg"), []byte("EN DISCO"), 0o644); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		ClaveHMAC: claveTest, DirImg: dirImg,
		TMDB: &meta.Cliente{Base: fake.URL, BaseImg: fake.URL, Clave: "C", Idioma: "es-MX", HTTP: fake.Client()}}))
	t.Cleanup(srv.Close)
	cli := &http.Client{Timeout: 3 * time.Second}
	get := func(ruta string) (int, string, error) {
		req, _ := http.NewRequest("GET", srv.URL+"/solicitar/img/"+ruta, nil)
		req.AddCookie(ck)
		r, err := cli.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b), nil
	}

	lenta := make(chan error, 1)
	go func() {
		c, _, err := get("w342/lenta.jpg")
		if err == nil && c != http.StatusOK {
			err = fmt.Errorf("status %d", c)
		}
		lenta <- err
	}()
	select {
	case <-llego:
	case <-time.After(3 * time.Second):
		t.Fatal("the fake TMDB did not receive the slow download")
	}
	if c, b, err := get("w342/cache.jpg"); err != nil || c != http.StatusOK || b != "EN DISCO" {
		t.Fatalf("cached during a slow download: %d %q %v", c, b, err)
	}
	if c, b, err := get("w500/otra.jpg"); err != nil || c != http.StatusOK || b != "IMG:/w500/otra.jpg" {
		t.Fatalf("another download during a slow one: %d %q %v", c, b, err)
	}
	soltar()
	if err := <-lenta; err != nil {
		t.Fatalf("slow download: %v", err)
	}

	antes := topeDescargaImg
	topeDescargaImg = 50 * time.Millisecond
	t.Cleanup(func() { topeDescargaImg = antes })
	if c, _, err := get("w342/colgada.jpg"); err != nil || c != http.StatusBadGateway {
		t.Fatalf("with the limit expired: %d %v, want 502", c, err)
	}
}
