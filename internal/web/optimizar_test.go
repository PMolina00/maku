package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/session"
	"github.com/PMolina00/maku/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type colaWeb struct{ est map[int64]optim.Estado }

func (c colaWeb) Estado(id int64, _ string) optim.Estado {
	if e, ok := c.est[id]; ok {
		return e
	}
	return optim.Estado{Fase: optim.FaseNinguno}
}
func (c colaWeb) Encolar(t optim.Trabajo) { c.est[t.FileID] = optim.Estado{Fase: optim.FasePendiente} }

func TestAPIOptimizar(t *testing.T) {
	raiz := t.TempDir()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	// Files inside the root: one with MPEG-4 video and one with audio only.
	lib, err := st.InsertarLibrary(store.Library{Kind: "movie", Root: raiz})
	if err != nil {
		t.Fatal(err)
	}
	nuevo := func(nombre string, ss ...store.Stream) int64 {
		tit, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: nombre})
		id, err := st.InsertarFile(store.File{TitleID: tit, Path: filepath.Join(raiz, nombre), Container: "avi", Duration: 3})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range ss {
			s.FileID = id
			if _, err := st.InsertarStream(s); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	conVideo := nuevo("a.avi", store.Stream{Idx: 0, Type: "v", Codec: "mpeg4"}, store.Stream{Idx: 1, Type: "a", Codec: "mp3", Channels: 2})
	sinVideo := nuevo("b.mka", store.Stream{Idx: 0, Type: "a", Codec: "mp3", Channels: 2})
	for _, n := range []string{"a.avi", "b.mka"} {
		if err := os.WriteFile(filepath.Join(raiz, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	ck := &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}
	cola := colaWeb{map[int64]optim.Estado{}}
	g, err := session.NuevoGestor(st, ffrun.New(ffrun.DefaultConfig()), "", "", filepath.Join(t.TempDir(), "seg"), session.Opciones{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Cerrar)
	montar := func(c ColaOptim) *httptest.Server {
		srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
			Raices: []string{raiz}, ClaveHMAC: claveTest, Optim: c, Sesiones: g}))
		t.Cleanup(srv.Close)
		return srv
	}
	srv := montar(cola)
	llamar := func(metodo, url string, sesion bool) (int, string) {
		req, _ := http.NewRequest(metodo, srv.URL+url, nil)
		if sesion {
			req.AddCookie(ck)
		}
		c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	u := fmt.Sprintf("/api/optimizar/%d", conVideo)
	if c, b := llamar("GET", u, true); c != 200 || !strings.Contains(b, `"fase":"ninguno"`) {
		t.Fatalf("initial GET: %d %s", c, b)
	}
	c, b := llamar("POST", u, true)
	var o optimJSON
	if json.Unmarshal([]byte(b), &o) != nil || c != 202 || o.Fase != optim.FasePendiente {
		t.Fatalf("POST: %d %s", c, b)
	}
	if c, b := llamar("GET", u, true); c != 200 || !strings.Contains(b, `"fase":"pendiente"`) {
		t.Fatalf("GET after enqueuing: %d %s", c, b)
	}
	if c, _ := llamar("POST", fmt.Sprintf("/api/optimizar/%d", sinVideo), true); c != 409 {
		t.Errorf("without video: %d", c)
	}
	if c, _ := llamar("POST", "/api/optimizar/9999", true); c != 404 {
		t.Errorf("nonexistent: %d", c)
	}
	if c, _ := llamar("POST", u, false); c != http.StatusSeeOther && c != http.StatusUnauthorized {
		t.Errorf("without a session: %d", c)
	}
	otro, _ := http.NewRequest("POST", srv.URL+u, nil)
	otro.AddCookie(ck)
	otro.Header.Set("Origin", "http://otro.example")
	ro, err := http.DefaultClient.Do(otro)
	if err != nil {
		t.Fatal(err)
	}
	ro.Body.Close()
	if ro.StatusCode != http.StatusForbidden {
		t.Errorf("POST from another origin: %d, want 403", ro.StatusCode)
	}
	// MPEG-4 video: the route is Externo for the video and /api/play offers the optimization status.
	req, _ := http.NewRequest("POST", srv.URL+fmt.Sprintf("/api/play/%d", conVideo), strings.NewReader(`{"video":["h264"],"audio":["aac"]}`))
	req.AddCookie(ck)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var play struct {
		Via   string
		Optim *optimJSON
	}
	err = json.NewDecoder(r.Body).Decode(&play)
	r.Body.Close()
	if err != nil || play.Via != "externo" || play.Optim == nil || play.Optim.Fase != optim.FasePendiente {
		t.Errorf("/api/play: %v %+v %+v", err, play, play.Optim)
	}
	// An account without "administrar" neither sees nor queues the preparation, and /api/play does not offer it.
	hu, _ := bcrypt.GenerateFromPassword([]byte("y"), bcrypt.MinCost)
	cid, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(hu), Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	tokU, err := a.NuevaSesionDe(cid)
	if err != nil {
		t.Fatal(err)
	}
	ckAdmin := ck
	ck = &http.Cookie{Name: cookieSesion, Value: tokU}
	if c, _ := llamar("GET", u, true); c != http.StatusForbidden {
		t.Errorf("GET without permission: %d, want 403", c)
	}
	if c, _ := llamar("POST", fmt.Sprintf("/api/optimizar/%d", sinVideo), true); c != http.StatusForbidden {
		t.Errorf("POST without permission: %d, want 403", c)
	}
	req, _ = http.NewRequest("POST", srv.URL+fmt.Sprintf("/api/play/%d", conVideo), strings.NewReader(`{"video":["h264"],"audio":["aac"]}`))
	req.AddCookie(ck)
	if r, err = http.DefaultClient.Do(req); err != nil {
		t.Fatal(err)
	}
	play.Optim = nil
	err = json.NewDecoder(r.Body).Decode(&play)
	r.Body.Close()
	if err != nil || play.Via != "externo" || play.Optim != nil {
		t.Errorf("/api/play without permission should not offer optim: %v %+v", err, play)
	}
	ck = ckAdmin
	srv = montar(nil)
	if c, _ := llamar("GET", u, true); c != 503 {
		t.Errorf("without a queue: %d", c)
	}
}
