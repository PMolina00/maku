package web

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
)

func entornoAdmin(t *testing.T, pedidos *int) (*httptest.Server, *http.Cookie, *store.Store) {
	t.Helper()
	st, err := store.Abrir(t.TempDir() + "/a.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	a := auth.Nuevo(string(h), st)
	tok, exp, _ := a.NuevaSesion()
	dir := t.TempDir()
	est := scan.Estado{Fase: scan.FasePreparando, Total: 20, Hechos: 7, ArchivoActual: "Peli/p.mkv", Inicio: time.Now().Add(-time.Minute),
		Resumen:        scan.Resumen{Nuevos: 3, Borrados: 2},
		UltimosErrores: []scan.ErrorArchivo{{Archivo: "mal/x.mkv", Error: "probe falló"}}}
	srv := httptest.NewServer(NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: a, Store: st, Raices: []string{dir}, ClaveHMAC: claveTest,
		PedirEscaneo: func() { *pedidos++ },
		Admin:        &AdminDeps{EstadoEscaneo: func() scan.Estado { return est }, DirCache: dir, DirDatos: dir, TMDBActivo: true, Escuchar: []string{"127.0.0.1:8097"}}}))
	t.Cleanup(srv.Close)
	return srv, &http.Cookie{Name: cookieSesion, Value: tok, Expires: exp}, st
}

func TestAdminPagina(t *testing.T) {
	var pedidos int
	srv, ck, st := entornoAdmin(t, &pedidos)
	sembrar(t, st)
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/z"})
	perdido, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Perdida", Year: 1999})
	st.MarcarNoEncontrado(perdido, time.Now())

	if r, _ := pedir(t, srv.URL+"/admin", nil, ""); r.Request.URL.Path != "/login" {
		t.Errorf("sin sesión debe redirigir a /login: %s", r.Request.URL.Path)
	}
	r, cuerpo := pedir(t, srv.URL+"/admin", ck, "")
	if r.StatusCode != 200 {
		t.Fatalf("estado %d", r.StatusCode)
	}
	for _, s := range []string{"Preparando archivos", `value="7"`, `max="20"`, "Peli/p.mkv", "mal/x.mkv", "probe falló", "Escanear ahora",
		"Películas", "Perdida (1999)", "Títulos no encontrados", "Identificados", "Espacio libre", "127.0.0.1:8097", `href="/admin"`, "Panel", "Reproducciones activas", "Caché de segmentos", `data-med="progreso"`, "7/20", "Reproduciendo ahora", "Preparando", "Apariencia", `data-tema="neotokyo"`, "Valkyrie", "assets/tema.js"} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("la página no contiene %q", s)
		}
	}
	if japones.MatchString(cuerpo) {
		t.Error("el HTML contiene caracteres japoneses")
	}
}

func TestAdminEstadoJSONYEscanear(t *testing.T) {
	var pedidos int
	srv, ck, _ := entornoAdmin(t, &pedidos)
	_, cuerpo := pedir(t, srv.URL+"/api/admin/estado", ck, "")
	var j struct {
		Fase          string `json:"fase"`
		Hechos, Total int
		Nuevos        string `json:"nuevos"`
		Lampara       string `json:"lampara"`
		Medidores     map[string]struct {
			Lectura string `json:"lectura"`
			Pct     int    `json:"pct"`
		} `json:"medidores"`
		Sesiones []map[string]string `json:"sesiones"`
	}
	if err := json.Unmarshal([]byte(cuerpo), &j); err != nil || j.Fase != "preparando" || j.Hechos != 7 || j.Total != 20 || j.Nuevos != "3" {
		t.Fatalf("json = %+v (%v) %q", j, err, cuerpo)
	}
	if j.Lampara != "live" || j.Medidores["progreso"].Lectura != "7/20" || j.Medidores["progreso"].Pct != 35 || j.Medidores["cache"].Lectura == "" || j.Sesiones == nil {
		t.Errorf("json sin medidores o sesiones: %q", cuerpo)
	}
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, _ := http.NewRequest("POST", srv.URL+"/admin/escanear", nil)
	req.AddCookie(ck)
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/admin" || pedidos != 1 {
		t.Errorf("escanear: %d %q pedidos=%d", r.StatusCode, r.Header.Get("Location"), pedidos)
	}
}

func TestAdminNoMuestraSecretos(t *testing.T) {
	var pedidos int
	srv, ck, _ := entornoAdmin(t, &pedidos)
	_, cuerpo := pedir(t, srv.URL+"/admin", ck, "")
	for _, s := range []string{"CLAVE-TMDB-SECRETA", "bcrypt", string(claveTest)} {
		if strings.Contains(cuerpo, s) {
			t.Errorf("la página contiene %q", s)
		}
	}
	if !strings.Contains(cuerpo, "Activado") {
		t.Error("debería decir que TMDB está activado")
	}
}

func TestTemaJSServido(t *testing.T) {
	var pedidos int
	srv, ck, _ := entornoAdmin(t, &pedidos)
	r, cuerpo := pedir(t, srv.URL+assets.URLTema, nil, "")
	if r.StatusCode != 200 || !strings.Contains(cuerpo, "maku-tema") || !strings.Contains(cuerpo, "data-tema") {
		t.Fatalf("tema.js: %d %q", r.StatusCode, cuerpo)
	}
	_, login := pedir(t, srv.URL+"/login", nil, "")
	_, admin := pedir(t, srv.URL+"/admin", ck, "")
	for _, h := range []string{login, admin} {
		if !strings.Contains(h, `<script src="`+assets.URLTema+`"></script>`) {
			t.Error("el head no enlaza tema.js de forma síncrona")
		}
	}
}
