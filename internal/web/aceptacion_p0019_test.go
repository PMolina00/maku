package web

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// NuevoRouter calls each registered function once, with the router's mux and Deps,
// and after the current registrarX functions.
func TestAceptacionRegistrarRutasInvocaUnaVez(t *testing.T) {
	var llamadas [2]int
	var muxes [2]*http.ServeMux
	var deps [2]Deps
	var rutaExistente [2]bool
	for i := range llamadas {
		i := i
		registrarRutas(func(mux *http.ServeMux, d Deps) {
			llamadas[i]++
			muxes[i] = mux
			deps[i] = d
			req, _ := http.NewRequest("POST", "/title/1/lista", nil)
			_, patron := mux.Handler(req)
			rutaExistente[i] = patron != ""
		})
	}
	_, _, dirImg, st, _ := entornoIdentificar(t, false)
	for i := range llamadas {
		if llamadas[i] != 1 {
			t.Errorf("function %d called %d times, want 1", i, llamadas[i])
		}
		if muxes[i] == nil {
			t.Errorf("function %d received a nil mux", i)
		}
		if deps[i].Store != st || deps[i].DirImg != dirImg || string(deps[i].ClaveHMAC) != string(claveTest) {
			t.Errorf("function %d did not receive the router's Deps", i)
		}
		if !rutaExistente[i] {
			t.Errorf("function %d was called before the current registrarX functions", i)
		}
	}
	if muxes[0] != muxes[1] {
		t.Error("the functions must receive the same mux")
	}
}

// A registered route answers over HTTP and requires a session like the others.
func TestAceptacionRutaRegistradaExigeSesion(t *testing.T) {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET /test/ping", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "pong")
		})
	})
	srv, ck, _, _, _ := entornoIdentificar(t, false)
	ruta := srv.URL + "/test/ping"

	r, c := pedir(t, ruta, ck, "")
	if r.StatusCode != http.StatusOK || c != "pong" {
		t.Errorf("with a session: %d %q", r.StatusCode, c)
	}
	r, _ = pedir(t, ruta, nil, "")
	if r.Request.URL.Path != "/login" {
		t.Errorf("without a cookie it must end at /login, ended at %q", r.Request.URL.Path)
	}
	// Without following the redirect: it must be a redirect to /login.
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cli.Get(ruta)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode > 399 || !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Errorf("without a cookie: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// POSTs keep their behaviour
// (403 with a cross origin, normal response with the same origin).
func TestAceptacionMismoOrigen(t *testing.T) {
	srv, ck, _, _, id := entornoIdentificar(t, true)
	base := srv.URL + "/title/" + itoa64(id)
	casos := []struct {
		nombre, ruta string
		form         url.Values
	}{
		{"identificar", base + "/identificar", url.Values{"tmdb_id": {"10"}}},
		{"lista", base + "/lista", url.Values{}},
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	post := func(ruta, origen string, f url.Values) *http.Response {
		req, _ := http.NewRequest("POST", ruta, strings.NewReader(f.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", origen)
		req.AddCookie(ck)
		r, err := cli.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r
	}
	for _, c := range casos {
		if r := post(c.ruta, "http://otro.example", c.form); r.StatusCode != http.StatusForbidden {
			t.Errorf("%s with cross origin: %d, want 403", c.nombre, r.StatusCode)
		}
		r := post(c.ruta, srv.URL, c.form)
		if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/title/"+itoa64(id) {
			t.Errorf("%s with same origin: %d %q, want 303 to the title page", c.nombre, r.StatusCode, r.Header.Get("Location"))
		}
	}
}
