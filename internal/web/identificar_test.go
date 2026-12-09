package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// entornoIdentificar starts maku with a fake TMDB; with tmdb=false it leaves Deps.TMDB nil.
func entornoIdentificar(t *testing.T, tmdb bool) (*httptest.Server, *http.Cookie, string, *store.Store, int64) {
	t.Helper()
	fake := http.NewServeMux()
	fake.HandleFunc("/3/search/movie", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"results":[{"id":10,"title":"Fuego <b>","original_title":"Heat","overview":"Un ladrón y un policía.","release_date":"1995-12-15"}]}`)
	})
	fake.HandleFunc("/3/movie/10", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"title":"Fuego","original_title":"Heat","overview":"ok","release_date":"1995-12-15","poster_path":"/p.jpg","backdrop_path":""}`)
	})
	fake.HandleFunc("/3/movie/10/credits", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"cast":[{"name":"Al","character":"Vincent"}]}`)
	})
	fake.HandleFunc("/w342/", func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "POSTER") })
	ts := httptest.NewServer(fake)
	t.Cleanup(ts.Close)

	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/r"})
	id, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Heat", Year: 1995})
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	dirImg := t.TempDir()
	d := Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, ClaveHMAC: claveTest, DirImg: dirImg}
	if tmdb {
		d.TMDB = &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "CLAVE", Idioma: "es-MX", HTTP: ts.Client()}
	}
	srv := httptest.NewServer(NuevoRouter(d))
	t.Cleanup(srv.Close)
	return srv, &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}, dirImg, st, id
}

// publicar does a form POST without following redirects.
func publicar(t *testing.T, url string, ck *http.Cookie, f url.Values) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", url, strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if ck != nil {
		req.AddCookie(ck)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r, string(b)
}

func TestIdentificarListaCandidatos(t *testing.T) {
	srv, ck, _, _, id := entornoIdentificar(t, true)
	base := srv.URL + "/title/" + itoa64(id) + "/identificar"
	_, c := pedir(t, base, ck, "")
	if !strings.Contains(c, `value="Heat"`) || !strings.Contains(c, "Remove identification") {
		t.Error("missing the prefilled form or the remove button")
	}
	_, c = pedir(t, base+"?q=Heat&anio=1995", ck, "")
	for _, s := range []string{"Fuego &lt;b&gt;", "Heat", "1995", "Un ladrón y un policía.", "Use this", `name="tmdb_id" value="10"`} {
		if !strings.Contains(c, s) {
			t.Errorf("the list does not contain %q", s)
		}
	}
	if strings.Contains(c, "image.tmdb.org") || strings.Contains(c, "<img") {
		t.Error("there must be no external images")
	}
}

func TestIdentificarSinTMDB(t *testing.T) {
	srv, ck, _, _, id := entornoIdentificar(t, false)
	_, c := pedir(t, srv.URL+"/title/"+itoa64(id)+"/identificar", ck, "")
	if !strings.Contains(c, "TMDB is disabled") {
		t.Error("must explain that TMDB is disabled")
	}
}

func TestIdentificarPostReemplazaYQuita(t *testing.T) {
	srv, ck, dirImg, st, id := entornoIdentificar(t, true)
	ruta := srv.URL + "/title/" + itoa64(id) + "/identificar"
	viejo := filepath.Join(dirImg, itoa64(id), "ep", "1x1.jpg")
	os.MkdirAll(filepath.Dir(viejo), 0o750)
	os.WriteFile(viejo, []byte("VIEJO"), 0o640)

	r, _ := publicar(t, ruta, ck, url.Values{"tmdb_id": {"10"}})
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/title/"+itoa64(id) {
		t.Fatalf("redirect: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	m, _ := st.LeerMeta(id)
	if m.TmdbID != 10 || m.Titulo != "Fuego" || !m.ImagenesListas || len(m.Reparto) != 1 {
		t.Fatalf("metadata: %+v", m)
	}
	if b, _ := os.ReadFile(filepath.Join(dirImg, itoa64(id), "poster.jpg")); string(b) != "POSTER" {
		t.Error("missing the new poster")
	}
	if _, err := os.Stat(viejo); err == nil {
		t.Error("a previous image remained")
	}

	if r, _ := publicar(t, ruta, ck, url.Values{"quitar": {"1"}}); r.StatusCode != http.StatusSeeOther {
		t.Fatalf("remove: %d", r.StatusCode)
	}
	if m, _ := st.LeerMeta(id); m.Estado != store.MetaQuitado || m.TmdbID != 0 || m.Titulo != "" {
		t.Fatalf("removal must leave the title without metadata: %+v", m)
	}
	if _, err := os.Stat(filepath.Join(dirImg, itoa64(id))); err == nil {
		t.Error("images remained after removal")
	}
}

func TestIdentificarValidaYProtege(t *testing.T) {
	srv, ck, _, _, id := entornoIdentificar(t, true)
	ruta := srv.URL + "/title/" + itoa64(id) + "/identificar"
	for _, v := range []string{"abc", "-3", "0", "", "10; DROP", "1e3"} {
		if r, _ := publicar(t, ruta, ck, url.Values{"tmdb_id": {v}}); r.StatusCode != http.StatusBadRequest {
			t.Errorf("tmdb_id %q: status %d, want 400", v, r.StatusCode)
		}
	}
	if r, _ := publicar(t, ruta, nil, url.Values{"tmdb_id": {"10"}}); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Errorf("without a session it must redirect to /login: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	if r, _ := pedir(t, ruta, nil, ""); r.Request.URL.Path != "/login" {
		t.Error("GET without a session must redirect to /login")
	}
	req, _ := http.NewRequest("POST", ruta, strings.NewReader("tmdb_id=10"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://otro.example")
	req.AddCookie(ck)
	if r, err := http.DefaultClient.Do(req); err != nil || r.StatusCode != http.StatusForbidden {
		t.Errorf("a POST from another origin must give 403: %v", err)
	}
}

func itoa64(n int64) string { return strconv.FormatInt(n, 10) }
