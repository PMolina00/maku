package web

import (
	"context"
	"encoding/json"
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
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/session"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/testmedia"
)

func TestStreamHLS(t *testing.T) {
	ffmpeg, ffprobe := testmedia.Herramientas(t)
	datos, err := os.ReadFile(testmedia.MKV(t))
	if err != nil {
		t.Fatal(err)
	}
	raiz := testmedia.DirTemp(t)
	ruta := filepath.Join(raiz, "Peli (2020)", "Peli (2020).mkv")
	if err := os.MkdirAll(filepath.Dir(ruta), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ruta, datos, 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	// Un segundo archivo sin preparar (para el 409) se crea escaneando antes de preparar.
	if err := os.MkdirAll(filepath.Join(raiz, "Otra (2021)"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(raiz, "Otra (2021)", "Otra (2021).mkv"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := scan.Escanear(context.Background(), st, []string{raiz}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := scan.Preparar(context.Background(), st, ffprobe); err != nil {
		t.Fatal(err)
	}
	f, _, _ := st.FilePorPath(ruta)
	otro, _, _ := st.FilePorPath(filepath.Join(raiz, "Otra (2021)", "Otra (2021).mkv"))
	g, err := session.NuevoGestor(st, ffrun.New(ffrun.DefaultConfig()), ffmpeg, ffprobe, filepath.Join(testmedia.DirTemp(t), "seg"), session.Opciones{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Cerrar)
	hash, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	clave := []byte("0123456789abcdef0123456789abcdef")
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: auth.Nuevo(string(hash), st), Store: st, Raices: []string{raiz}, ClaveHMAC: clave, Sesiones: g}))
	t.Cleanup(srv.Close)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	ck := entrar(t, c, srv, "secreto").Cookies()[0]
	pedir := func(metodo, ruta, cuerpo string, conSesion bool) (*http.Response, []byte) {
		req, _ := http.NewRequest(metodo, srv.URL+ruta, strings.NewReader(cuerpo))
		if conSesion {
			req.AddCookie(ck)
		}
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r, b
	}
	play := "/api/play/" + strconv.FormatInt(f.ID, 10)
	caps := `{"video":["h264"],"audio":["aac","flac"]}`

	if r, _ := pedir("POST", play, caps, false); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Fatalf("sin sesión: %d", r.StatusCode)
	}
	for _, mal := range []string{"", "no es json"} {
		if r, _ := pedir("POST", play, mal, true); r.StatusCode != http.StatusBadRequest {
			t.Fatalf("cuerpo %q: %d", mal, r.StatusCode)
		}
	}
	if r, _ := pedir("POST", "/api/play/"+strconv.FormatInt(otro.ID, 10), caps, true); r.StatusCode != http.StatusConflict {
		t.Fatalf("sin preparar: %d", r.StatusCode)
	}

	r, b := pedir("POST", play, caps, true)
	var out struct {
		Via, URL, Externo string
		ExternoCaducaH    int `json:"externo_caduca_h"`
		Audios            []struct {
			Accion, Codec, Idioma string
			Canales               int
		}
	}
	if err := json.Unmarshal(b, &out); err != nil || r.StatusCode != 200 || out.Via != "hls" || len(out.Audios) != 2 {
		t.Fatalf("play: %d %s", r.StatusCode, b)
	}
	for i, a := range out.Audios { // campos que usa el selector de audio
		if a.Codec == "" || a.Canales == 0 || a.Accion == "" {
			t.Fatalf("audio %d sin datos para el selector: %s", i, b)
		}
	}
	if out.Externo == "" || out.ExternoCaducaH != 12 {
		t.Fatalf("HLS sin externo/caducidad: %s", b)
	}
	t.Logf("play: %s", b)
	u, _ := url.Parse(out.Externo)
	if !auth.VerificarToken(clave, u.Path+"?c="+u.Query().Get("c"), u.Query().Get("t"), time.Now()) {
		t.Fatalf("token externo inválido: %s", out.Externo)
	}
	base := strings.TrimSuffix(out.URL, "master.m3u8")
	for ruta, tipo := range map[string]string{out.URL: "application/vnd.apple.mpegurl", base + "v.m3u8": "application/vnd.apple.mpegurl",
		base + "v/init.mp4": "video/mp4", base + "v/0.m4s": "video/mp4", base + "a1/0.m4s": "video/mp4"} {
		if r, b := pedir("GET", ruta, "", true); r.StatusCode != 200 || r.Header.Get("Content-Type") != tipo || len(b) == 0 {
			t.Fatalf("%s: %d %q", ruta, r.StatusCode, r.Header.Get("Content-Type"))
		}
	}
	_, m1 := pedir("GET", out.URL+"?a=1", "", true)
	_, m0 := pedir("GET", out.URL, "", true)
	if !strings.Contains(string(m1), `URI="a1.m3u8"`) || strings.Count(string(m1), "EXT-X-MEDIA") != 1 || !strings.Contains(string(m0), `URI="a0.m3u8"`) {
		t.Fatalf("master por pista:\n?a=1: %s\nsin a: %s", m1, m0)
	}
	t.Logf("master:\n%s", func() []byte { _, b := pedir("GET", out.URL, "", true); return b }())
	for _, ruta := range []string{"/stream/nadie/master.m3u8", base + "zz.m3u8", base + "zz/init.mp4", base + "v/9999.m4s", base + "v/x.m4s"} {
		if r, _ := pedir("GET", ruta, "", true); r.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d, se esperaba 404", ruta, r.StatusCode)
		}
	}
}
