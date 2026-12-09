package web

import (
	"database/sql"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

// entornoP37 builds a server with an admin session, an account "sofi" and another without permissions ("luis").
// It also returns the database path to set 'actualizada' through a second connection.
type entornoP37 struct {
	srv     *httptest.Server
	admin   *http.Cookie
	luis    *http.Cookie
	st      *store.Store
	rutaDB  string
	sofiID  int64
	proximo int64
	titulos map[int64]string
}

func nuevoEntornoP37(t *testing.T) *entornoP37 {
	t.Helper()
	ruta := t.TempDir() + "/p37.db"
	st, err := store.Abrir(ruta)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)

	sofi, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.CrearCuenta(store.Cuenta{Usuario: "luis", Hash: string(h), Rol: "usuario", Activa: true, Creada: 1}); err != nil {
		t.Fatal(err)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"luis"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login of luis: %d with %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return &entornoP37{srv: srv, admin: &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}, luis: r.Cookies()[0],
		st: st, rutaDB: ruta, sofiID: sofi, proximo: 1000, titulos: map[int64]string{}}
}

// solicitud creates a request from sofi with that status and a fixed 'actualizada', and returns its id.
func (e *entornoP37) solicitud(t *testing.T, estado, motivo string, actualizada int64) int64 {
	t.Helper()
	e.proximo++
	titulo := fmt.Sprintf("Titulo %d", e.proximo)
	id, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: e.sofiID, Kind: "movie", TMDBID: e.proximo, Titulo: titulo, Estado: "pendiente"})
	if err != nil {
		t.Fatal(err)
	}
	e.titulos[id] = titulo
	if estado != "pendiente" || motivo != "" {
		if err := e.st.CambiarEstadoSolicitud(id, estado, motivo); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", e.rutaDB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE solicitud SET actualizada = ? WHERE id = ?`, actualizada, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func accionP37(id int64, accion string) string {
	return fmt.Sprintf("/admin/solicitudes/%d/%s", id, accion)
}

// posicion returns where the request's row appears (by its title, which is unique), or -1.
// It does not search by the approve action because only pending requests have it.
func (e *entornoP37) posicion(cuerpo string, id int64) int {
	return strings.Index(cuerpo, e.titulos[id]+" ·")
}

// At the top only pending and failed requests, with username and, for failed ones, the reason.
func TestAceptacionAbiertas(t *testing.T) {
	e := nuevoEntornoP37(t)
	pend := e.solicitud(t, "pendiente", "", 5000)
	fall := e.solicitud(t, "fallida", "motivo-de-fallo-p37", 5001)
	env := e.solicitud(t, "enviada", "", 6000)
	disp := e.solicitud(t, "disponible", "", 6001)
	rech := e.solicitud(t, "rechazada", "", 6002)

	r, cuerpo := pedir(t, e.srv.URL+"/admin/solicitudes", e.admin, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	pp, pf := e.posicion(cuerpo, pend), e.posicion(cuerpo, fall)
	if pp < 0 || pf < 0 {
		t.Fatalf("missing open requests on the screen: pending=%d failed=%d", pp, pf)
	}
	for _, res := range []int64{env, disp, rech} {
		pr := e.posicion(cuerpo, res)
		if pr < 0 {
			t.Fatalf("missing resolved request %d", res)
		}
		if pr < pp || pr < pf {
			t.Errorf("resolved request %d appears before the open ones", res)
		}
	}
	if !strings.Contains(cuerpo, "sofi") {
		t.Errorf("the username 'sofi' does not appear")
	}
	if !strings.Contains(cuerpo, "motivo-de-fallo-p37") {
		t.Errorf("the reason of the failed request does not appear")
	}
}

// With 51 resolved requests, 50 appear in descending 'actualizada' order; no pending or failed ones.
func TestAceptacionResueltas(t *testing.T) {
	e := nuevoEntornoP37(t)
	estados := []string{"enviada", "disponible", "rechazada"}
	// 'actualizada' = 2000 + (i*7 % 51): a permutation different from creation order.
	ids := map[int64]int64{} // id -> actualizada
	for i := 0; i < 51; i++ {
		act := int64(2000 + (i*7)%51)
		ids[e.solicitud(t, estados[i%3], "", act)] = act
	}
	abierta := e.solicitud(t, "pendiente", "", 100)
	fallida := e.solicitud(t, "fallida", "se-rompio", 101)

	_, cuerpo := pedir(t, e.srv.URL+"/admin/solicitudes", e.admin, "")
	pa, pf := e.posicion(cuerpo, abierta), e.posicion(cuerpo, fallida)
	if pa < 0 || pf < 0 {
		t.Fatalf("missing the open requests: %d %d", pa, pf)
	}
	type fila struct {
		pos int
		act int64
	}
	var visibles []fila
	for id, act := range ids {
		if p := e.posicion(cuerpo, id); p >= 0 {
			visibles = append(visibles, fila{p, act})
			if p < pa || p < pf {
				t.Errorf("resolved request %d appears before the open ones", id)
			}
		} else if act != 2000 {
			t.Errorf("missing resolved request %d (actualizada %d), only the oldest should be missing", id, act)
		}
	}
	if len(visibles) != 50 {
		t.Fatalf("visible resolved requests: %d, want 50", len(visibles))
	}
	for _, a := range visibles {
		if a.act == 2000 {
			t.Errorf("the oldest resolved request appears")
		}
		for _, b := range visibles {
			if a.act > b.act && a.pos > b.pos {
				t.Fatalf("wrong order: actualizada %d appears after %d", a.act, b.act)
			}
		}
	}
}

// An account without "administrar" gets 403 and no request data.
func TestAceptacionSinPermiso(t *testing.T) {
	e := nuevoEntornoP37(t)
	id := e.solicitud(t, "fallida", "motivo-secreto-p37", 5000)
	r, cuerpo := pedir(t, e.srv.URL+"/admin/solicitudes", e.luis, "")
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", r.StatusCode)
	}
	for _, s := range []string{"sofi", "motivo-secreto-p37", accionP37(id, "aprobar"), "Titulo "} {
		if strings.Contains(cuerpo, s) {
			t.Errorf("the 403 response contains %q", s)
		}
	}
}

// Pending requests have Approve and Reject (with the motivo field), failed ones only Retry
// and resolved ones no action; all are post forms to the action routes.
func TestAceptacionFormularios(t *testing.T) {
	e := nuevoEntornoP37(t)
	ids := []int64{
		e.solicitud(t, "pendiente", "", 5000),
		e.solicitud(t, "fallida", "algo", 5001),
		e.solicitud(t, "enviada", "", 5002),
	}
	_, cuerpo := pedir(t, e.srv.URL+"/admin/solicitudes", e.admin, "")
	quiero := map[int64][]string{ids[0]: {"aprobar", "rechazar"}, ids[1]: {"reintentar"}, ids[2]: nil}
	for _, id := range ids {
		for _, a := range []string{"aprobar", "rechazar", "reintentar"} {
			hay := strings.Contains(cuerpo, `action="`+accionP37(id, a)+`"`)
			if debe := slices.Contains(quiero[id], a); hay != debe {
				t.Errorf("request %d: form %q present = %v, want %v", id, a, hay, debe)
			}
		}
	}
	if n := strings.Count(cuerpo, `method="post"`); n < 3 {
		t.Errorf("method=\"post\" forms: %d, want at least 3", n)
	}
	if !strings.Contains(cuerpo, `name="motivo"`) {
		t.Errorf(`missing field name="motivo"`)
	}
}
