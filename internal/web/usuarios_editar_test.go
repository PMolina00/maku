package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

// POST /admin/usuarios/{id} with a nonexistent or non-numeric id gives 404.
func TestUsuariosEditarPOSTNoExiste(t *testing.T) {
	srv, ckAdmin, _ := entornoAdmin(t, new(int))
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, id := range []string{"9999", "abc"} {
		req, _ := http.NewRequest("POST", srv.URL+"/admin/usuarios/"+id, strings.NewReader("rol=usuario"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(ckAdmin)
		r, err := cli.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Errorf("id %s: status %d, want 404", id, r.StatusCode)
		}
	}
}

// GET /admin/usuarios/{id}: 200 with the stored values, 404 if it does not exist and 403 without permission.
func TestUsuariosEditarGET(t *testing.T) {
	srv, ckAdmin, st := entornoAdmin(t, new(int))
	h, _ := bcrypt.GenerateFromPassword([]byte("clave1234"), bcrypt.MinCost)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"sofi"}, "clave": {"clave1234"}})
	if err != nil || len(r.Cookies()) != 1 {
		t.Fatalf("login of sofi: %v", err)
	}
	r.Body.Close()
	ckSofi := r.Cookies()[0]

	ruta := fmt.Sprintf("%s/admin/usuarios/%d", srv.URL, id)
	casos := []struct {
		nombre, url string
		ck          *http.Cookie
		estado      int
		contiene    []string
	}{
		{"admin", ruta, ckAdmin, 200, []string{`value="sofi"`, `value="usuario" selected`, `name="solicitar" value="1" checked`, "<form"}},
		{"id inexistente", srv.URL + "/admin/usuarios/9999", ckAdmin, 404, nil},
		{"id no numérico", srv.URL + "/admin/usuarios/abc", ckAdmin, 404, nil},
		{"sofi sin permiso", ruta, ckSofi, 403, []string{"403"}},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			r, cuerpo := pedir(t, c.url, c.ck, "")
			if r.StatusCode != c.estado {
				t.Fatalf("status %d, want %d", r.StatusCode, c.estado)
			}
			for _, s := range c.contiene {
				if !strings.Contains(cuerpo, s) {
					t.Errorf("missing %q on the page", s)
				}
			}
		})
	}
}
