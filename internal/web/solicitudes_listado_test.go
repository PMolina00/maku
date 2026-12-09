package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

// cuentaP36 creates an account with the given permissions and returns its id and session cookie.
func cuentaP36(t *testing.T, e *entornoP29, usuario string, solicitar, administrar bool) (int64, *http.Cookie) {
	t.Helper()
	h, _ := bcrypt.GenerateFromPassword([]byte("clave36"), bcrypt.MinCost)
	id, err := e.st.CrearCuenta(store.Cuenta{Usuario: usuario, Hash: string(h), Rol: "usuario",
		Solicitar: solicitar, Administrar: administrar, Activa: true, Creada: time.Now().Unix()})
	if err != nil {
		t.Fatal(err)
	}
	r, _ := e.login(t, usuario, "clave36")
	if len(r.Cookies()) != 1 {
		t.Fatalf("login %s: %d with %d cookies", usuario, r.StatusCode, len(r.Cookies()))
	}
	return id, r.Cookies()[0]
}

func solicitudP36(t *testing.T, e *entornoP29, cuenta int64, tmdb int64, titulo, estado, motivo string) {
	t.Helper()
	_, err := e.st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "movie", TMDBID: tmdb,
		Titulo: titulo, Anio: 2001, Estado: estado, Motivo: motivo})
	if err != nil {
		t.Fatal(err)
	}
}

func paginaP36(t *testing.T, e *entornoP29, ck *http.Cookie) string {
	t.Helper()
	r, cuerpo := e.get(t, "/solicitudes", ck)
	if r.StatusCode != http.StatusOK {
		t.Fatalf("GET /solicitudes: %d", r.StatusCode)
	}
	return cuerpo
}

// 200, newest to oldest order and Spanish-language statuses.
func TestAceptacionListadoOrdenYEstados(t *testing.T) {
	e := montarP29(t)
	id, ck := cuentaP36(t, e, "ana", true, false)
	solicitudP36(t, e, id, 1, "Peli Uno", "pendiente", "")
	solicitudP36(t, e, id, 2, "Peli Dos", "enviada", "")
	solicitudP36(t, e, id, 3, "Peli Tres", "pendiente", "")
	cuerpo := paginaP36(t, e, ck)
	i1, i2, i3 := strings.Index(cuerpo, "Peli Uno"), strings.Index(cuerpo, "Peli Dos"), strings.Index(cuerpo, "Peli Tres")
	if i1 < 0 || i2 < 0 || i3 < 0 || !(i3 < i2 && i2 < i1) {
		t.Errorf("wrong order: one=%d two=%d three=%d", i1, i2, i3)
	}
	if !strings.Contains(cuerpo, "2001") {
		t.Error("missing the year")
	}

	casos := []struct{ estado, texto string }{
		{"pendiente", "Pending"}, {"enviada", "Sent"}, {"disponible", "Available"},
		{"rechazada", "Rejected"}, {"fallida", "Failed"},
	}
	for i, c := range casos {
		e2 := montarP29(t)
		id2, ck2 := cuentaP36(t, e2, "bea", true, false)
		solicitudP36(t, e2, id2, int64(100+i), "Titulo Estado", c.estado, "")
		if p := paginaP36(t, e2, ck2); !strings.Contains(p, c.texto) {
			t.Errorf("state %s: %q does not appear", c.estado, c.texto)
		}
	}
}

// Rejection reason and link only on the resolved available request.
func TestAceptacionMotivoYEnlace(t *testing.T) {
	e := montarP29(t)
	id, ck := cuentaP36(t, e, "ana", true, false)
	lib, err := e.st.InsertarLibrary(store.Library{Kind: "movie", Root: "/tmp/p36"})
	if err != nil {
		t.Fatal(err)
	}
	tit, err := e.st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Disp", Year: 2001})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.GuardarMeta(store.Meta{TitleID: tit, TmdbID: 555, Titulo: "Disp"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	solicitudP36(t, e, id, 555, "Disp", "disponible", "")
	solicitudP36(t, e, id, 556, "Rech", "rechazada", "Ya existe en la biblioteca")
	solicitudP36(t, e, id, 557, "Pend", "pendiente", "")
	cuerpo := paginaP36(t, e, ck)
	if !strings.Contains(cuerpo, "Ya existe en la biblioteca") {
		t.Error("missing the rejection reason")
	}
	if n := strings.Count(cuerpo, `href="/title/`); n != 1 {
		t.Errorf("want a single link to /title/, got %d", n)
	}
	if !strings.Contains(cuerpo, `href="/title/`+strings.TrimSpace(itoaP36(tit))+`"`) {
		t.Errorf("missing link to /title/%d", tit)
	}
}

func itoaP36(n int64) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

// The technical detail of a failed request is visible only to whoever has "administrar".
func TestAceptacionDetalleTecnicoSoloAdministrar(t *testing.T) {
	const detalle = "timeout contacting indexer"
	e := montarP29(t)
	idA, ckA := cuentaP36(t, e, "ana", true, false)
	idB, ckB := cuentaP36(t, e, "root", true, true)
	solicitudP36(t, e, idA, 1, "Falla A", "fallida", detalle)
	solicitudP36(t, e, idB, 2, "Falla B", "fallida", detalle)
	if p := paginaP36(t, e, ckA); strings.Contains(p, detalle) {
		t.Error("the account without administrar sees the technical detail")
	}
	if p := paginaP36(t, e, ckB); !strings.Contains(p, detalle) {
		t.Error("the account with administrar does not see the technical detail")
	}
}

// Each account sees only its own requests.
func TestAceptacionAislamientoEntreCuentas(t *testing.T) {
	e := montarP29(t)
	idA, ckA := cuentaP36(t, e, "ana", true, false)
	idB, ckB := cuentaP36(t, e, "beto", true, false)
	solicitudP36(t, e, idA, 1, "Título A", "pendiente", "")
	solicitudP36(t, e, idB, 2, "Título B", "pendiente", "")
	pa, pb := paginaP36(t, e, ckA), paginaP36(t, e, ckB)
	if !strings.Contains(pa, "Título A") || strings.Contains(pa, "Título B") {
		t.Error("account A sees foreign content or not its own")
	}
	if !strings.Contains(pb, "Título B") || strings.Contains(pb, "Título A") {
		t.Error("account B sees foreign content or not its own")
	}
}

// Empty state; the link to /solicitar only with permission.
func TestAceptacionEstadoVacio(t *testing.T) {
	e := montarP29(t)
	_, con := cuentaP36(t, e, "con", true, false)
	_, sin := cuentaP36(t, e, "sin", false, false)
	if p := paginaP36(t, e, con); !strings.Contains(p, `href="/solicitar"`) {
		t.Error("with permission there must be a link to /solicitar")
	}
	if p := paginaP36(t, e, sin); strings.Contains(p, "/solicitar") {
		t.Error("without permission there must be no link to /solicitar")
	}
}
