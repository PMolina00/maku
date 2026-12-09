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

// Deletes the account with everything it owns on correct confirmation; rejects a wrong confirmation and the own account.
// The last active admin account branch is not reachable over HTTP (whoever deletes is always another active admin).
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
		t.Errorf("wrong confirmation: status %d, want 400", e)
	}
	if e := borrar(yo.ID, "admin"); e != 400 {
		t.Errorf("own account: status %d, want 400", e)
	}
	if _, hay, _ := st.CuentaPorID(id); !hay {
		t.Fatal("the account should not have been deleted")
	}
	if _, hay, _ := st.CuentaPorID(yo.ID); !hay {
		t.Fatal("the own account should not have been deleted")
	}
	// With two active admins, deleting the other works and takes its profiles with it.
	id2, err := st.CrearCuenta(store.Cuenta{Usuario: "admin2", Hash: "x", Rol: "admin", Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if e := borrar(id2, "admin2"); e != 303 {
		t.Errorf("delete second admin: status %d, want 303", e)
	}
	if _, hay, _ := st.CuentaPorID(id2); hay {
		t.Error("admin2 still exists")
	}
	if ps, _ := st.PerfilesDe(id2); len(ps) != 0 {
		t.Errorf("admin2's profiles after deleting = %d", len(ps))
	}
	// sofi's data that must disappear with her.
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
		t.Fatalf("sofi's session: %v", err)
	}
	if e := borrar(id, "sofi"); e != 303 {
		t.Errorf("deleted: status %d, want 303", e)
	}
	if _, hay, _ := st.CuentaPorID(id); hay {
		t.Error("the account still exists")
	}
	if ps, _ := st.PerfilesDe(id); len(ps) != 0 {
		t.Errorf("sofi's profiles after deleting = %d", len(ps))
	}
	if au.Valida(token) {
		t.Error("sofi's session is still valid")
	}
	if l, _ := st.IDsLista(perfil); len(l) != 0 {
		t.Errorf("sofi's My list after deleting = %v", l)
	}
	if ss, _ := st.SolicitudesDeCuenta(id); len(ss) != 0 {
		t.Errorf("sofi's requests after deleting = %d", len(ss))
	}
}
