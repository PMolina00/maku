package web

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// paginaLogin fetches /login with the given cookie value and Accept-Language and returns the body.
func paginaLogin(t *testing.T, cookie, acepta string) string {
	t.Helper()
	srv, c := clienteLogin(t)
	req, _ := http.NewRequest("GET", srv.URL+"/login", nil)
	if cookie != "" {
		req.AddCookie(&http.Cookie{Name: cookieIdioma, Value: cookie})
	}
	if acepta != "" {
		req.Header.Set("Accept-Language", acepta)
	}
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return string(b)
}

func TestIdiomaSegunCookieYAcceptLanguage(t *testing.T) {
	casos := []struct {
		nombre, cookie, acepta, quiere string
	}{
		{"default is English", "", "", `<html lang="en"`},
		{"Accept-Language es", "", "es-AR,es;q=0.9", `<html lang="es"`},
		{"Accept-Language other", "", "fr-FR,de;q=0.8", `<html lang="en"`},
		{"cookie beats Accept-Language", "en", "es-ES,es", `<html lang="en"`},
		{"cookie es", "es", "en-US", `<html lang="es"`},
		{"unknown cookie falls back to Accept-Language", "xx", "es", `<html lang="es"`},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			if b := paginaLogin(t, c.cookie, c.acepta); !strings.Contains(b, c.quiere) {
				t.Errorf("want %s in the page", c.quiere)
			}
		})
	}
}

func TestSelectorIdiomaFijaLaCookie(t *testing.T) {
	srv, c := clienteLogin(t)
	r, err := c.PostForm(srv.URL+"/idioma", url.Values{"lang": {"es"}, "volver": {"/login?x=1"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login?x=1" {
		t.Fatalf("status %d, Location %q; want 303 to /login?x=1", r.StatusCode, r.Header.Get("Location"))
	}
	var ck *http.Cookie
	for _, k := range r.Cookies() {
		if k.Name == cookieIdioma {
			ck = k
		}
	}
	if ck == nil || ck.Value != "es" || ck.Path != "/" || !ck.HttpOnly {
		t.Fatalf("language cookie = %+v", ck)
	}
}

func TestSelectorIdiomaRechazaValoresDesconocidos(t *testing.T) {
	srv, c := clienteLogin(t)
	for _, v := range []string{"", "fr", "es; Path=/admin", "../es"} {
		r, err := c.PostForm(srv.URL+"/idioma", url.Values{"lang": {v}})
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusBadRequest || len(r.Cookies()) != 0 {
			t.Errorf("lang=%q: status %d, %d cookies; want 400 and none", v, r.StatusCode, len(r.Cookies()))
		}
	}
}

func TestSelectorIdiomaSoloRedirigeAlMismoSitio(t *testing.T) {
	srv, c := clienteLogin(t)
	for _, volver := range []string{"https://example.com/", "//example.com/x", "/\\example.com", "example.com", "", "javascript:alert(1)", "/%0d%0aSet-Cookie:x=y"} {
		r, err := c.PostForm(srv.URL+"/idioma", url.Values{"lang": {"en"}, "volver": {volver}})
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if loc := r.Header.Get("Location"); r.StatusCode != http.StatusSeeOther || !strings.HasPrefix(loc, "/") || strings.HasPrefix(loc, "//") || strings.Contains(loc, "\\") {
			t.Errorf("volver=%q: status %d, Location %q", volver, r.StatusCode, loc)
		}
	}
}

func TestSelectorIdiomaOtroOrigen403(t *testing.T) {
	srv, c := clienteLogin(t)
	req, _ := http.NewRequest("POST", srv.URL+"/idioma", strings.NewReader("lang=es"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", "http://other.example")
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusForbidden || len(r.Cookies()) != 0 {
		t.Errorf("cross-origin switch: status %d, %d cookies; want 403 and none", r.StatusCode, len(r.Cookies()))
	}
}

func TestDestinoLocal(t *testing.T) {
	for in, quiere := range map[string]string{
		"/":                     "/",
		"/title/7?x=1#a":        "/title/7?x=1#a",
		"//evil.example":        "/",
		"/\\evil.example":       "/",
		"https://evil.example/": "/",
		"evil":                  "/",
		"/a\r\nb":               "/",
	} {
		if got := destinoLocal(in); got != quiere {
			t.Errorf("destinoLocal(%q) = %q, want %q", in, got, quiere)
		}
	}
}
