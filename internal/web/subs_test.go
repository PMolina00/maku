package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/session"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/testmedia"
)

func TestRutasSubs(t *testing.T) {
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
	srt := "1\n00:00:00,100 --> 00:00:01,000\nHola\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(ruta), "Peli (2020).es.srt"), []byte(srt), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Abrir(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	if _, err := scan.Escanear(context.Background(), st, []string{raiz}); err != nil {
		t.Fatal(err)
	}
	// Prepared without subtitles: extraction happens on demand.
	if _, _, err := scan.Preparar(context.Background(), st, ffprobe); err != nil {
		t.Fatal(err)
	}
	f, _, _ := st.FilePorPath(ruta)
	// Simulated VobSub track (real extraction fails without data and is skipped).
	if _, err := st.InsertarStream(store.Stream{FileID: f.ID, Idx: 50, Type: "s", Codec: "dvd_subtitle", Lang: "spa"}); err != nil {
		t.Fatal(err)
	}
	dirSubs := filepath.Join(testmedia.DirTemp(t), "subs")
	ejec := ffrun.New(ffrun.DefaultConfig())
	g, err := session.NuevoGestor(st, ejec, ffmpeg, ffprobe, filepath.Join(testmedia.DirTemp(t), "seg"), session.Opciones{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(g.Cerrar)
	hash, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Auth: auth.Nuevo(string(hash), st), Store: st, Raices: []string{raiz}, ClaveHMAC: []byte("0123456789abcdef0123456789abcdef"),
		Sesiones: g, Subs: &scan.OpcionesSubs{Ejecutor: ejec, FFmpeg: ffmpeg, Dir: dirSubs}}))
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
	id := strconv.FormatInt(f.ID, 10)
	base := "/subs/" + id + "/"

	// POST /api/play lists the tracks (ASS and SRT of the MKV, both "ass").
	_, b := pedir("POST", "/api/play/"+id, `{"video":["h264"],"audio":["aac"]}`, true)
	var out struct{ Subs []subJSON }
	if err := json.Unmarshal(b, &out); err != nil || len(out.Subs) != 4 || out.Subs[0].Formato != "ass" || out.Subs[1].Formato != "ass" || out.Subs[2].Formato != "vob" || out.Subs[2].Idx != 50 {
		t.Fatalf("subs in play: %s", b)
	}
	if e := out.Subs[3]; e.Idx != 1000 || e.Idioma != "spa" || e.Titulo != "External" {
		t.Fatalf("external: %+v", e)
	}
	if r, b := pedir("GET", base+"1000.vtt", "", true); r.StatusCode != 200 || !strings.Contains(string(b), "Hola") {
		t.Fatalf("1000.vtt: %d %s", r.StatusCode, b)
	}
	idx := strconv.FormatInt(out.Subs[0].Idx, 10)

	// Without a session.
	if r, _ := pedir("GET", base+idx+".ass", "", false); r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login" {
		t.Fatalf("without a session: %d", r.StatusCode)
	}
	// With a session, extracting on demand.
	for ruta, tipo := range map[string]string{base + idx + ".ass": "text/plain; charset=utf-8",
		base + idx + ".vtt": "text/vtt; charset=utf-8", base + "fonts.json": "application/json",
		base + "font/DejaVuSansMono-Oblique.ttf": "font/ttf"} {
		r, b := pedir("GET", ruta, "", true)
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != tipo || len(b) == 0 || !strings.HasPrefix(r.Header.Get("Cache-Control"), "private, max-age=") {
			t.Errorf("%s: %d %q %d bytes", ruta, r.StatusCode, r.Header.Get("Content-Type"), len(b))
		}
	}
	// VobSub: {idx}.vob.json is served if it exists (extraction already happened above).
	if r, _ := pedir("GET", base+"50.vob.json", "", true); r.StatusCode != http.StatusNotFound {
		t.Errorf("nonexistent vob.json: %d", r.StatusCode)
	}
	if err := os.WriteFile(filepath.Join(dirSubs, id, "50.vob.json"), []byte(`{"ancho":720,"alto":480,"cues":[]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if r, b := pedir("GET", base+"50.vob.json", "", true); r.StatusCode != 200 || r.Header.Get("Content-Type") != "application/json" || !strings.Contains(string(b), "720") {
		t.Errorf("vob.json: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
	// Invalid paths.
	for _, ruta := range []string{base + "font/..%2F..%2Fx", base + "font/otra.ttf", base + "font/fonts.json",
		base + "x.ass", base + idx + ".txt", base + "listo.json", "/subs/999/" + idx + ".ass", "/subs/abc/fonts.json"} {
		if r, _ := pedir("GET", ruta, "", true); r.StatusCode != http.StatusNotFound && r.StatusCode != http.StatusBadRequest {
			t.Errorf("%s: %d, want 404/400", ruta, r.StatusCode)
		}
	}
}
