package web

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/store"
)

// cuentaP36 crea una cuenta con los permisos dados y devuelve su id y su cookie de sesión.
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
		t.Fatalf("login %s: %d con %d cookies", usuario, r.StatusCode, len(r.Cookies()))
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

// CA-1: 200, orden de más nueva a más antigua y estados en español.
func TestAceptacionP36CA1ListadoOrdenYEstados(t *testing.T) {
	e := montarP29(t)
	id, ck := cuentaP36(t, e, "ana", true, false)
	solicitudP36(t, e, id, 1, "Peli Uno", "pendiente", "")
	solicitudP36(t, e, id, 2, "Peli Dos", "enviada", "")
	solicitudP36(t, e, id, 3, "Peli Tres", "pendiente", "")
	cuerpo := paginaP36(t, e, ck)
	i1, i2, i3 := strings.Index(cuerpo, "Peli Uno"), strings.Index(cuerpo, "Peli Dos"), strings.Index(cuerpo, "Peli Tres")
	if i1 < 0 || i2 < 0 || i3 < 0 || !(i3 < i2 && i2 < i1) {
		t.Errorf("orden incorrecto: uno=%d dos=%d tres=%d", i1, i2, i3)
	}
	if !strings.Contains(cuerpo, "2001") {
		t.Error("falta el año")
	}

	casos := []struct{ estado, texto string }{
		{"pendiente", "Pendiente"}, {"enviada", "Enviada"}, {"disponible", "Disponible"},
		{"rechazada", "Rechazada"}, {"fallida", "Fallida"},
	}
	for i, c := range casos {
		e2 := montarP29(t)
		id2, ck2 := cuentaP36(t, e2, "bea", true, false)
		solicitudP36(t, e2, id2, int64(100+i), "Titulo Estado", c.estado, "")
		if p := paginaP36(t, e2, ck2); !strings.Contains(p, c.texto) {
			t.Errorf("estado %s: no aparece %q", c.estado, c.texto)
		}
	}
}

// CA-2: motivo de rechazo y enlace solo en la disponible resuelta.
func TestAceptacionP36CA2MotivoYEnlace(t *testing.T) {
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
		t.Error("falta el motivo de la rechazada")
	}
	if n := strings.Count(cuerpo, `href="/title/`); n != 1 {
		t.Errorf("se esperaba un único enlace a /title/, hay %d", n)
	}
	if !strings.Contains(cuerpo, `href="/title/`+strings.TrimSpace(itoaP36(tit))+`"`) {
		t.Errorf("falta el enlace a /title/%d", tit)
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

// CA-3: el detalle técnico de una fallida solo lo ve quien tiene "administrar".
func TestAceptacionP36CA3DetalleTecnicoSoloAdministrar(t *testing.T) {
	const detalle = "timeout contacting indexer"
	e := montarP29(t)
	idA, ckA := cuentaP36(t, e, "ana", true, false)
	idB, ckB := cuentaP36(t, e, "root", true, true)
	solicitudP36(t, e, idA, 1, "Falla A", "fallida", detalle)
	solicitudP36(t, e, idB, 2, "Falla B", "fallida", detalle)
	if p := paginaP36(t, e, ckA); strings.Contains(p, detalle) {
		t.Error("la cuenta sin administrar ve el detalle técnico")
	}
	if p := paginaP36(t, e, ckB); !strings.Contains(p, detalle) {
		t.Error("la cuenta con administrar no ve el detalle técnico")
	}
}

// CA-4: cada cuenta ve solo lo suyo.
func TestAceptacionP36CA4AislamientoEntreCuentas(t *testing.T) {
	e := montarP29(t)
	idA, ckA := cuentaP36(t, e, "ana", true, false)
	idB, ckB := cuentaP36(t, e, "beto", true, false)
	solicitudP36(t, e, idA, 1, "Título A", "pendiente", "")
	solicitudP36(t, e, idB, 2, "Título B", "pendiente", "")
	pa, pb := paginaP36(t, e, ckA), paginaP36(t, e, ckB)
	if !strings.Contains(pa, "Título A") || strings.Contains(pa, "Título B") {
		t.Error("la cuenta A ve contenido ajeno o no ve el suyo")
	}
	if !strings.Contains(pb, "Título B") || strings.Contains(pb, "Título A") {
		t.Error("la cuenta B ve contenido ajeno o no ve el suyo")
	}
}

// CA-5: estado vacío; el enlace a /solicitar solo con permiso.
func TestAceptacionP36CA5EstadoVacio(t *testing.T) {
	e := montarP29(t)
	_, con := cuentaP36(t, e, "con", true, false)
	_, sin := cuentaP36(t, e, "sin", false, false)
	if p := paginaP36(t, e, con); !strings.Contains(p, `href="/solicitar"`) {
		t.Error("con permiso debe haber enlace a /solicitar")
	}
	if p := paginaP36(t, e, sin); strings.Contains(p, "/solicitar") {
		t.Error("sin permiso no debe haber enlace a /solicitar")
	}
}
