package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
)

// CA-1: NuevoRouter invoca cada función registrada una vez, con el mux y las Deps
// del router, y después de los registrarX actuales.
func TestAceptacionCA1RegistrarRutasInvocaUnaVez(t *testing.T) {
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
			t.Errorf("función %d invocada %d veces, quería 1", i, llamadas[i])
		}
		if muxes[i] == nil {
			t.Errorf("función %d recibió mux nil", i)
		}
		if deps[i].Store != st || deps[i].DirImg != dirImg || string(deps[i].ClaveHMAC) != string(claveTest) {
			t.Errorf("función %d no recibió las Deps del router", i)
		}
		if !rutaExistente[i] {
			t.Errorf("función %d se invocó antes de los registrarX actuales", i)
		}
	}
	if muxes[0] != muxes[1] {
		t.Error("las funciones deben recibir el mismo mux")
	}
}

// CA-2: una ruta registrada responde por HTTP y exige sesión como las demás.
func TestAceptacionCA2RutaRegistradaExigeSesion(t *testing.T) {
	registrarRutas(func(mux *http.ServeMux, d Deps) {
		mux.HandleFunc("GET /aceptacion-p0019/ping", func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, "pong-p0019")
		})
	})
	srv, ck, _, _, _ := entornoIdentificar(t, false)
	ruta := srv.URL + "/aceptacion-p0019/ping"

	r, c := pedir(t, ruta, ck, "")
	if r.StatusCode != http.StatusOK || c != "pong-p0019" {
		t.Errorf("con sesión: %d %q", r.StatusCode, c)
	}
	r, _ = pedir(t, ruta, nil, "")
	if r.Request.URL.Path != "/login" {
		t.Errorf("sin cookie debe acabar en /login, acabó en %q", r.Request.URL.Path)
	}
	// Sin seguir la redirección: debe ser una redirección a /login.
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := cli.Get(ruta)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode < 300 || resp.StatusCode > 399 || !strings.HasPrefix(resp.Header.Get("Location"), "/login") {
		t.Errorf("sin cookie: %d %q", resp.StatusCode, resp.Header.Get("Location"))
	}
}

// CA-3: mismoOrigen vive en origen.go con una sola definición, y los POST
// mantienen su comportamiento (403 con origen cruzado, respuesta normal con origen propio).
func TestAceptacionCA3MismoOrigen(t *testing.T) {
	archivos, _ := filepath.Glob("*.go")
	var donde []string
	for _, a := range archivos {
		if strings.HasSuffix(a, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), a, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == "mismoOrigen" {
				donde = append(donde, a)
			}
		}
	}
	if len(donde) != 1 || donde[0] != "origen.go" {
		t.Errorf("mismoOrigen debe tener una sola definición en origen.go, hay: %v", donde)
	}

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
			t.Errorf("%s con origen cruzado: %d, quería 403", c.nombre, r.StatusCode)
		}
		r := post(c.ruta, srv.URL, c.form)
		if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/title/"+itoa64(id) {
			t.Errorf("%s con origen propio: %d %q, quería 303 a la ficha", c.nombre, r.StatusCode, r.Header.Get("Location"))
		}
	}
}
