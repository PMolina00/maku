package web

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/web/assets"
)

func TestPaginaReproductor(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, _, fileP, fileE := sembrar(t, st)
	for _, c := range []struct {
		id       int64
		titulo   string
		episodio bool
	}{{fileP, "Akira", false}, {fileE, "Lain", true}} {
		r, cuerpo := pedir(t, fmt.Sprintf("%s/play/%d", srv.URL, c.id), ck, "")
		if r.StatusCode != 200 {
			t.Fatalf("play %d: %d", c.id, r.StatusCode)
		}
		for _, s := range []string{"<video", fmt.Sprintf(`data-file="%d"`, c.id), c.titulo, assets.URLHls, assets.URLPlayer, assets.URLControles, `role="status"`, `role="slider"`, `aria-valuenow=`, `id="panel"`, `aria-expanded="false"`, `id="audio-lista"`, `id="subs-lista"`, `data-vel="1.5"`, `id="btn-play"`, `id="pantalla"`, `id="externo"`, `id="copiar"`, "Copiar enlace", `id="optim-caja" class="dp-frame mk-rp-optim" hidden`, "Preparar versión compatible", "Para mpv o VLC"} {
			if !strings.Contains(cuerpo, s) {
				t.Errorf("play %d sin %q", c.id, s)
			}
		}
		if strings.Contains(cuerpo, " controls") || strings.Contains(cuerpo, "dp-crt") || strings.Contains(cuerpo, "mk-tabbar") || strings.Contains(cuerpo, "dp-tabbar") {
			t.Errorf("play %d: trae controles nativos, CRT o navegación general", c.id)
		}
		if c.episodio != strings.Contains(cuerpo, "T1 · E1") {
			t.Errorf("play %d: marca de episodio incorrecta", c.id)
		}
	}
	for _, u := range []string{assets.URLHls, assets.URLPlayer, assets.URLControles} {
		r, _ := pedir(t, srv.URL+u, nil, "")
		if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Type"), "javascript") ||
			!strings.Contains(r.Header.Get("Cache-Control"), "max-age=31536000") {
			t.Errorf("%s: %d %q %q", u, r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("Cache-Control"))
		}
	}
	if r, _ := pedir(t, srv.URL+"/play/9999", ck, ""); r.StatusCode != 404 {
		t.Errorf("play inexistente: %d", r.StatusCode)
	}
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if r, err := c.Get(srv.URL + "/play/1"); err != nil || r.StatusCode != 303 || r.Header.Get("Location") != "/login" {
		t.Errorf("sin sesión: %v %v", r, err)
	}
	for _, u := range []string{"/", fmt.Sprintf("/title/%d", peli)} {
		_, cuerpo := pedir(t, srv.URL+u, ck, "")
		if strings.Contains(cuerpo, "hls.min") || strings.Contains(cuerpo, "player.js") {
			t.Errorf("%s carga scripts del reproductor", u)
		}
	}
}

func TestVendorYPesoJS(t *testing.T) {
	d := "assets/static/vendor/hlsjs/"
	for _, f := range []string{"hls.min.js", "LICENSE", "VERSION.md"} {
		if _, err := os.Stat(d + f); err != nil {
			t.Errorf("falta %s: %v", f, err)
		}
	}
	css, _ := assets.FS.ReadFile("static/maku.css")
	js, _ := assets.FS.ReadFile("static/player.js")
	ctl, _ := assets.FS.ReadFile("static/controles.js")
	js = append(js, ctl...)
	bus, _ := assets.FS.ReadFile("static/buscar.js")
	js = append(js, bus...)
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = zw.Write(append(css, js...))
	zw.Close()
	if b.Len() >= 60<<10 {
		t.Fatalf("JS+CSS propio gzip de %d bytes (>= 60 KiB)", b.Len())
	}
	t.Logf("css+player.js gzip: %d bytes", b.Len())
	if regexp.MustCompile(`[\x{3040}-\x{30FF}\x{4E00}-\x{9FFF}]`).Match(js) {
		t.Error("player.js contiene caracteres japoneses")
	}
}

func TestSubtitulosCargaDiferida(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	_, _, fileP, _ := sembrar(t, st)
	_, cuerpo := pedir(t, fmt.Sprintf("%s/play/%d", srv.URL, fileP), ck, "")
	for _, s := range []string{`id="subs-lista"`, `id="lienzo"`, assets.URLSubs} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("play sin %q", s)
		}
	}
	if strings.Contains(strings.ToLower(cuerpo), "jassub") || strings.Contains(cuerpo, "libpgs") {
		t.Error("el HTML inicial referencia jassub/libpgs")
	}
	r, _ := pedir(t, srv.URL+"/assets/vendor/jassub/jassub-worker.wasm", nil, "")
	if r.StatusCode != 200 || r.Header.Get("Content-Type") != "application/wasm" {
		t.Errorf("wasm: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
}
