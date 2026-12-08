package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// cambiarClaveT hace POST /cuenta/clave contra un servidor con una cuenta de prueba.
func cambiarClaveT(t *testing.T, srv *httptest.Server, cli *http.Client, token, nueva, repetir string) int {
	t.Helper()
	f := url.Values{"actual": {"claveanterior"}, "nueva": {nueva}, "repetir": {repetir}}
	req, _ := http.NewRequest("POST", srv.URL+"/cuenta/clave", strings.NewReader(f.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	req.AddCookie(&http.Cookie{Name: cookieSesion, Value: token})
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	io.Copy(io.Discard, r.Body)
	return r.StatusCode
}

// Los fallos de longitud o de repetición no cuentan contra el límite por IP.
func TestCuentaClaveFallosDeFormatoNoCuentanIntento(t *testing.T) {
	st, err := store.Abrir(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("claveanterior"), bcrypt.MinCost)
	a := auth.Nuevo("", st)
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "anaformato", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	token, err := a.NuevaSesionDe(id)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

	for i := 0; i < 6; i++ {
		corta := cambiarClaveT(t, srv, cli, token, "corta", "corta")
		distinta := cambiarClaveT(t, srv, cli, token, "nuevaclave1", "nuevaclave2")
		if corta != http.StatusBadRequest || distinta != http.StatusBadRequest {
			t.Fatalf("ronda %d: estados %d y %d, esperado 400", i+1, corta, distinta)
		}
	}
	larga := strings.Repeat("a", 73)
	if estado := cambiarClaveT(t, srv, cli, token, larga, larga); estado != http.StatusBadRequest {
		t.Fatalf("nueva de 73 bytes: estado %d, esperado 400", estado)
	}
	if _, ok := a.VerificarCuenta("anaformato", "claveanterior"); !ok {
		t.Fatal("la contraseña anterior debía seguir sirviendo")
	}
	if !a.Valida(token) {
		t.Fatal("la sesión debía seguir válida")
	}
	if estado := cambiarClaveT(t, srv, cli, token, "nuevaclave1", "nuevaclave1"); estado != http.StatusSeeOther {
		t.Fatalf("cambio correcto: estado %d, esperado 303", estado)
	}
}
