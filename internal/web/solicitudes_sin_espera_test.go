package web

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// agregadorP53 is a fake destination: Comprobar returns err.
type agregadorP53 struct{ err error }

func (agregadorP53) Agregar(context.Context, int64) error { return nil }
func (a agregadorP53) Comprobar(context.Context) error    { return a.err }

// paginaAdminP53 mounts /admin with the given requests service, seeds requests
// by status and returns the code and HTML of GET /admin with an admin session.
func paginaAdminP53(t *testing.T, radarr, sonarr solicitud.Agregador, estados []string) (int, string) {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/p53.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	for i, estado := range estados {
		id, err := st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: "movie", TMDBID: int64(9000 + i), Titulo: "Titulo P53", Estado: "pendiente"})
		if err != nil {
			t.Fatal(err)
		}
		if estado != "pendiente" {
			if err := st.CambiarEstadoSolicitud(id, estado, "motivo"); err != nil {
				t.Fatal(err)
			}
		}
	}
	dir := t.TempDir()
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{dir}, ClaveHMAC: claveTest,
		Solicitudes: solicitud.Nuevo(st, nil, radarr, sonarr),
		Admin:       &AdminDeps{EstadoEscaneo: func() scan.Estado { return scan.Estado{} }, DirCache: dir, DirDatos: dir, Escuchar: []string{"127.0.0.1:8097"}}}))
	t.Cleanup(srv.Close)
	r, cuerpo := pedir(t, srv.URL+"/admin", &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}, "")
	return r.StatusCode, cuerpo
}

// /admin no longer shows the Radarr/Sonarr status (it lives under Connections).
// It used to check those lines and the pending ones on /admin; now it checks they are absent.
func comprobarSinSolicitudesP53(t *testing.T, codigo int, cuerpo string) {
	t.Helper()
	if codigo != 200 {
		t.Fatalf("status %d, want 200", codigo)
	}
	for _, s := range []string{"Dashboard", "Appearance", `href="/admin/conexiones"`} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("the page does not contain %q", s)
		}
	}
	for _, s := range []string{"Radarr:", "Sonarr:", "Pendientes: "} {
		if strings.Contains(cuerpo, s) {
			t.Errorf("the page contains %q", s)
		}
	}
}

// Connected (not configured) and down: /admin has no Requests section.
func TestAceptacionSinSeccionSolicitudes(t *testing.T) {
	codigo, cuerpo := paginaAdminP53(t, agregadorP53{}, nil, []string{"pendiente", "enviada"})
	comprobarSinSolicitudesP53(t, codigo, cuerpo)
	codigo, cuerpo = paginaAdminP53(t,
		agregadorP53{err: errors.New("radarr down")}, agregadorP53{err: errors.New("sonarr down")}, nil)
	comprobarSinSolicitudesP53(t, codigo, cuerpo)
}

// lentoP53 counts its calls to Comprobar and takes 10 s.
type lentoP53 struct{ llamadas *atomic.Int32 }

func (lentoP53) Agregar(context.Context, int64) error { return nil }
func (l lentoP53) Comprobar(ctx context.Context) error {
	l.llamadas.Add(1)
	select {
	case <-time.After(10 * time.Second):
	case <-ctx.Done():
	}
	return nil
}

// Loading /admin does not call Comprobar and answers in under 2 s.
func TestAceptacionNoEspera(t *testing.T) {
	var n atomic.Int32
	ini := time.Now()
	codigo, _ := paginaAdminP53(t, lentoP53{&n}, lentoP53{&n}, nil)
	if codigo != 200 || time.Since(ini) > 2*time.Second || n.Load() != 0 {
		t.Fatalf("status %d in %v with %d calls", codigo, time.Since(ini), n.Load())
	}
}
