package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

// Sign-up validates user, password, role and duplicates: 400 with a message and no changes, or 303.
func TestUsuariosAltaValidacion(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: "x", Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	casos := []struct {
		nombre, usuario, clave, rol string
		estado                      int
		campo                       string
	}{
		{"corto", "ab", "clave1234", "usuario", 400, "username"},
		{"33 caracteres", strings.Repeat("a", 33), "clave1234", "usuario", 400, "username"},
		{"espacio", "so fi", "clave1234", "usuario", 400, "username"},
		{"signo", "sofi!", "clave1234", "usuario", 400, "username"},
		{"clave de 7", "nuevo", "1234567", "usuario", 400, "password"},
		{"clave de 73 bytes", "nuevo", strings.Repeat("c", 73), "usuario", 400, "password"},
		{"rol root", "nuevo", "clave1234", "root", 400, "role"},
		{"admin repetido", "admin", "clave1234", "usuario", 400, "username"},
		{"SOFI repetido", "SOFI", "clave1234", "usuario", 400, "username"},
		{"3 caracteres", "abc", "clave1234", "usuario", 303, ""},
		{"32 caracteres", strings.Repeat("b", 32), "clave1234", "usuario", 303, ""},
		{"signos válidos", "a.b-c_1", "12345678", "usuario", 303, ""},
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			antes, _ := st.ListarCuentas()
			datos := url.Values{"usuario": {c.usuario}, "clave": {c.clave}, "rol": {c.rol}}
			req, _ := http.NewRequest("POST", srv.URL+"/admin/usuarios", strings.NewReader(datos.Encode()))
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Origin", srv.URL)
			req.AddCookie(ck)
			r, err := cli.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer r.Body.Close()
			if r.StatusCode != c.estado {
				t.Fatalf("status %d, want %d", r.StatusCode, c.estado)
			}
			despues, _ := st.ListarCuentas()
			if c.estado == 303 {
				if len(despues) != len(antes)+1 {
					t.Errorf("the account was not created")
				}
				return
			}
			var b strings.Builder
			buf := make([]byte, 4096)
			for {
				n, err := r.Body.Read(buf)
				b.Write(buf[:n])
				if err != nil {
					break
				}
			}
			if !strings.Contains(b.String(), "The "+c.campo) && !strings.Contains(b.String(), "That username") {
				t.Errorf("the HTML does not carry the message for field %s", c.campo)
			}
			if len(despues) != len(antes) {
				t.Errorf("the accounts table changed")
			}
		})
	}
}

// Accounts are sorted by username, case-insensitively.
func TestUsuariosOrdenSinMayusculas(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	for _, u := range []string{"Zeta", "sofi", "beto"} {
		if _, err := st.CrearCuenta(store.Cuenta{Usuario: u, Hash: "x", Rol: "usuario", Activa: true, Creada: 1}); err != nil {
			t.Fatal(err)
		}
	}
	_, cuerpo := pedir(t, srv.URL+"/admin/usuarios", ck, "")
	pos := -1
	for _, u := range []string{">admin<", ">beto<", ">sofi<", ">Zeta<"} {
		i := strings.Index(cuerpo, u)
		if i <= pos {
			t.Fatalf("%s out of order (pos %d, previous %d)", u, i, pos)
		}
		pos = i
	}
}
