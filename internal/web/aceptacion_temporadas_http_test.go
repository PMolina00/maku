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

// entornoTmp: una película, una serie con [1,2] y una serie sin temporadas (anterior a la 012),
// todas de la cuenta "sofi"; devuelve la sesión de sofi y la de admin.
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
		t.Fatalf("login de sofi: %d con %d cookies", r.StatusCode, len(r.Cookies()))
	}
	return srv, r.Cookies()[0], &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}
}

// trozosPorTitulo parte el HTML: para cada título, desde su aparición hasta la del siguiente título.
func trozosPorTitulo(t *testing.T, cuerpo string) map[string]string {
	t.Helper()
	pos := map[string]int{}
	var orden []string
	for _, ti := range []string{tituloPeliTmp, tituloSerieTmp, tituloVieja} {
		i := strings.Index(cuerpo, ti)
		if i < 0 {
			t.Fatalf("no aparece %q en la página", ti)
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
	for _, p := range []string{"Temporada", "Serie completa", "Especiales"} {
		if strings.Contains(trozo, p) {
			t.Errorf("%s no debe contener %q", quien, p)
		}
	}
}

// CA-2: GET /solicitudes muestra el texto de temporadas en las series y nada en la película.
func TestAceptacionTemporadasMisSolicitudes(t *testing.T) {
	srv, sofi, _ := montarTemporadasListas(t)
	r, cuerpo := pedir(t, srv.URL+"/solicitudes", sofi, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	tr := trozosPorTitulo(t, cuerpo)
	if !strings.Contains(tr[tituloSerieTmp], "Temporadas 1, 2") {
		t.Errorf("la serie nueva no muestra \"Temporadas 1, 2\": %s", tr[tituloSerieTmp])
	}
	if !strings.Contains(tr[tituloVieja], "Serie completa") {
		t.Errorf("la serie antigua no muestra \"Serie completa\": %s", tr[tituloVieja])
	}
	sinTextoTemporadas(t, tr[tituloPeliTmp], "la película")
}

// CA-3: GET /admin/solicitudes muestra el texto en un <span> tras el título de cada serie.
func TestAceptacionTemporadasAdminSolicitudes(t *testing.T) {
	srv, _, admin := montarTemporadasListas(t)
	r, cuerpo := pedir(t, srv.URL+"/admin/solicitudes", admin, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d, quería 200", r.StatusCode)
	}
	tr := trozosPorTitulo(t, cuerpo)
	for titulo, texto := range map[string]string{tituloSerieTmp: "Temporadas 1, 2", tituloVieja: "Serie completa"} {
		re := regexp.MustCompile(`<span[^>]*>\s*` + regexp.QuoteMeta(texto) + `\s*</span>`)
		trozo := tr[titulo]
		sinTitulo := strings.TrimPrefix(trozo, titulo)
		if !re.MatchString(sinTitulo) {
			t.Errorf("la fila de %q no tiene un <span> con %q después del título: %s", titulo, texto, trozo)
		}
	}
	sinTextoTemporadas(t, tr[tituloPeliTmp], "la fila de la película")
}
