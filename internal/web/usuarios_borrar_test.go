package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// CA-1 y CA-2: borra la cuenta con todo lo suyo con confirmación correcta; rechaza confirmación errónea y la cuenta propia.
// La rama de la última cuenta admin activa no es alcanzable por HTTP (quien borra es siempre otro admin activo).
func TestUsuariosBorrar(t *testing.T) {
	srv, ck, st := entornoAdmin(t, new(int))
	id, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: "x", Rol: "usuario", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	yo, _, _ := st.CuentaPorUsuario("admin")
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	borrar := func(id int64, confirmar string) int {
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/admin/usuarios/%d/borrar", srv.URL, id), strings.NewReader(url.Values{"confirmar": {confirmar}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set("Origin", srv.URL)
		req.AddCookie(ck)
		r, err := cli.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		return r.StatusCode
	}
	if e := borrar(id, "otro"); e != 400 {
		t.Errorf("confirmación errónea: estado %d, quería 400", e)
	}
	if e := borrar(yo.ID, "admin"); e != 400 {
		t.Errorf("cuenta propia: estado %d, quería 400", e)
	}
	if _, hay, _ := st.CuentaPorID(id); !hay {
		t.Fatal("la cuenta no debería haberse borrado")
	}
	if _, hay, _ := st.CuentaPorID(yo.ID); !hay {
		t.Fatal("la cuenta propia no debería haberse borrado")
	}
	// Con dos admins activos, borrar la otra funciona y se llevan sus perfiles.
	id2, err := st.CrearCuenta(store.Cuenta{Usuario: "admin2", Hash: "x", Rol: "admin", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if e := borrar(id2, "admin2"); e != 303 {
		t.Errorf("borrar segundo admin: estado %d, quería 303", e)
	}
	if _, hay, _ := st.CuentaPorID(id2); hay {
		t.Error("admin2 sigue existiendo")
	}
	if ps, _ := st.PerfilesDe(id2); len(ps) != 0 {
		t.Errorf("perfiles de admin2 tras borrar = %d", len(ps))
	}
	// Datos de sofi que deben desaparecer con ella.
	perfil, err := st.CrearPerfil(id, "extra", "")
	if err != nil {
		t.Fatal(err)
	}
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movies", Root: "/m"})
	tit, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "P", Year: 2020})
	if err := st.FijarLista(perfil, tit, true); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: id, Kind: "movie", TMDBID: 7, Titulo: "X", Estado: "pendiente"}); err != nil {
		t.Fatal(err)
	}
	au := auth.Nuevo("", st)
	token, err := au.NuevaSesionDe(id)
	if err != nil || !au.Valida(token) {
		t.Fatalf("sesión de sofi: %v", err)
	}
	if e := borrar(id, "sofi"); e != 303 {
		t.Errorf("borrado: estado %d, quería 303", e)
	}
	if _, hay, _ := st.CuentaPorID(id); hay {
		t.Error("la cuenta sigue existiendo")
	}
	if ps, _ := st.PerfilesDe(id); len(ps) != 0 {
		t.Errorf("perfiles de sofi tras borrar = %d", len(ps))
	}
	if au.Valida(token) {
		t.Error("la sesión de sofi sigue válida")
	}
	if l, _ := st.IDsLista(perfil); len(l) != 0 {
		t.Errorf("Mi lista de sofi tras borrar = %v", l)
	}
	if ss, _ := st.SolicitudesDeCuenta(id); len(ss) != 0 {
		t.Errorf("solicitudes de sofi tras borrar = %d", len(ss))
	}
}
