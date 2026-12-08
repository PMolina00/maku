package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

// CA-2: la página de edición trae el formulario POST de contraseña nueva.
func TestClaveFormularioEnEdicion(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	r, cuerpo := pedir(t, fmt.Sprintf("%s/admin/usuarios/%d", srv.URL, id), ck, "")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("estado %d", r.StatusCode)
	}
	for _, s := range []string{
		`method="post"`,
		fmt.Sprintf(`action="/admin/usuarios/%d/clave"`, id),
		`type="password"`,
		`name="clave"`,
	} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("falta %s en la página", s)
		}
	}
}

// Cuenta inexistente o id inválido: 404 sin tocar nada.
func TestClaveCuentaInexistente(t *testing.T) {
	srv, ck, _ := entornoAdmin(t, new(int))
	for _, id := range []string{"9999", "abc"} {
		req, _ := http.NewRequest("POST", srv.URL+"/admin/usuarios/"+id+"/clave", strings.NewReader(url.Values{"clave": {"clave-valida-123"}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(ck)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Errorf("id %s: estado %d, quería 404", id, r.StatusCode)
		}
	}
}
