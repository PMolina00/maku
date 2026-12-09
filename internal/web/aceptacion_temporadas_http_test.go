package web

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/store"
)

const (
	tituloPeliTmp  = "Pelicula Zeta Tmp"
	tituloSerieTmp = "Serie Alfa Tmp"
	tituloVieja    = "Serie Beta Tmp"
)

// entornoTmp: a movie, a series with [1,2] and a series without seasons (predating migration 012),
// all from the account "sofi"; returns sofi's session and admin's.
func montarTemporadasListas(t *testing.T) (srv *httptest.Server, sofi, admin *http.Cookie) {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/tmp.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("clave"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	srv = httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest}))
	t.Cleanup(srv.Close)

	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []store.Solicitud{
		{CuentaID: cuenta, Kind: "movie", TMDBID: 9001, Titulo: tituloPeliTmp, Estado: "pendiente"},
		{CuentaID: cuenta, Kind: "show", TMDBID: 9002, Titulo: tituloSerieTmp, Estado: "pendiente", Temporadas: []int{1, 2}},
		{CuentaID: cuenta, Kind: "show", TMDBID: 9003, Titulo: tituloVieja, Estado: "pendiente"},
	} {
		if _, err := st.CrearSolicitud(x); err != nil {
			t.Fatal(err)
		}
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.PostForm(srv.URL+"/login", url.Values{"usuario": {"sofi"}, "clave": {"clave"}})
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if len(r.Cookies()) != 1 {
		t.Fatalf("login of sofi: %d with %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return srv, r.Cookies()[0], &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}
}

// trozosPorTitulo splits the HTML: for each title, from its appearance to the next title's.
func trozosPorTitulo(t *testing.T, cuerpo string) map[string]string {
	t.Helper()
	pos := map[string]int{}
	var orden []string
	for _, ti := range []string{tituloPeliTmp, tituloSerieTmp, tituloVieja} {
		i := strings.Index(cuerpo, ti)
		if i < 0 {
			t.Fatalf("%q does not appear on the page", ti)
		}
		pos[ti] = i
		orden = append(orden, ti)
	}
	sort.Slice(orden, func(a, b int) bool { return pos[orden[a]] < pos[orden[b]] })
	res := map[string]string{}
	for i, ti := range orden {
		fin := len(cuerpo)
		if i+1 < len(orden) {
			fin = pos[orden[i+1]]
		}
		res[ti] = cuerpo[pos[ti]:fin]
	}
	return res
}

func sinTextoTemporadas(t *testing.T, trozo, quien string) {
	t.Helper()
	for _, p := range []string{"Season", "Full series", "Specials"} {
		if strings.Contains(trozo, p) {
			t.Errorf("%s must not contain %q", quien, p)
		}
	}
}

// GET /solicitudes shows the seasons text on series and nothing on the movie.
func TestAceptacionTemporadasMisSolicitudes(t *testing.T) {
	srv, sofi, _ := montarTemporadasListas(t)
	r, cuerpo := pedir(t, srv.URL+"/solicitudes", sofi, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	tr := trozosPorTitulo(t, cuerpo)
	if !strings.Contains(tr[tituloSerieTmp], "Seasons 1, 2") {
		t.Errorf("the new series does not show the seasons text: %s", tr[tituloSerieTmp])
	}
	if !strings.Contains(tr[tituloVieja], "Full series") {
		t.Errorf("the old series does not show the whole-series label: %s", tr[tituloVieja])
	}
	sinTextoTemporadas(t, tr[tituloPeliTmp], "la película")
}

// GET /admin/solicitudes shows the text in a <span> after each series title.
func TestAceptacionTemporadasAdminSolicitudes(t *testing.T) {
	srv, _, admin := montarTemporadasListas(t)
	r, cuerpo := pedir(t, srv.URL+"/admin/solicitudes", admin, "")
	if r.StatusCode != 200 {
		t.Fatalf("status %d, want 200", r.StatusCode)
	}
	tr := trozosPorTitulo(t, cuerpo)
	for titulo, texto := range map[string]string{tituloSerieTmp: "Seasons 1, 2", tituloVieja: "Full series"} {
		re := regexp.MustCompile(`<span[^>]*>\s*` + regexp.QuoteMeta(texto) + `\s*</span>`)
		trozo := tr[titulo]
		sinTitulo := strings.TrimPrefix(trozo, titulo)
		if !re.MatchString(sinTitulo) {
			t.Errorf("the row of %q has no <span> with %q after the title: %s", titulo, texto, trozo)
		}
	}
	sinTextoTemporadas(t, tr[tituloPeliTmp], "la fila de la película")
}
