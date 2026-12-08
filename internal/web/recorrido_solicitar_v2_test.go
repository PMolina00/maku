package web

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

const (
	peliBibZ2   = 11
	peliTendZ2  = 12
	peliBuscZ2  = 603
	serieZ2     = 1399
	serieCompZ2 = 2000
	tvdbZ2      = 81189
)

// sonarrZ2 es un Sonarr falso que anota cada POST/PUT por "método ruta" y puede devolver la serie con id.
type sonarrZ2 struct {
	mu    sync.Mutex
	reg   map[string][]map[string]any
	conID atomic.Bool
}

func (s *sonarrZ2) serie() map[string]any {
	m := map[string]any{"tvdbId": tvdbZ2, "title": "Serie Falsa", "seasons": temporadasZ2("seasonNumber", 0, 1, 2, 3)}
	if s.conID.Load() {
		m["id"] = 7
	}
	return m
}

func (s *sonarrZ2) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/api/v3/qualityprofile":
		jsonRS(w, []map[string]any{{"id": 1, "name": "HD"}})
	case r.URL.Path == "/api/v3/rootfolder":
		jsonRS(w, []map[string]any{{"path": "/media"}})
	case r.URL.Path == "/api/v3/series/lookup":
		jsonRS(w, []any{s.serie()})
	case r.Method == http.MethodGet:
		jsonRS(w, s.serie())
	default:
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		s.mu.Lock()
		s.reg[r.Method+" "+r.URL.Path] = append(s.reg[r.Method+" "+r.URL.Path], m)
		s.mu.Unlock()
		jsonRS(w, map[string]any{"id": 7})
	}
}

func (s *sonarrZ2) recibido(clave string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reg[clave]
}

func temporadasZ2(campo string, nums ...int) []map[string]any {
	var l []map[string]any
	for _, n := range nums {
		l = append(l, map[string]any{campo: n, "episode_count": 5, "monitored": false})
	}
	return l
}

func TestRecorridoSolicitarV2Z2(t *testing.T) {
	e := montarZ01a(t)
	var imgs atomic.Int32
	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		imgs.Add(1)
		_, _ = w.Write([]byte("jpg"))
	}))
	t.Cleanup(imgSrv.Close)
	tmdbSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/3/trending/all/week":
			jsonRS(w, map[string]any{"results": []map[string]any{
				{"media_type": "movie", "id": peliBibZ2, "title": "Peli Biblioteca"},
				{"media_type": "movie", "id": peliTendZ2, "title": "Peli Tendencia"}}})
		case p == "/3/search/multi":
			jsonRS(w, map[string]any{"results": []map[string]any{{"media_type": "movie", "id": peliBuscZ2, "title": "Matrix", "poster_path": "/mx.jpg"}}})
		case p == "/3/movie/603":
			jsonRS(w, map[string]any{"id": peliBuscZ2, "title": "Matrix", "overview": "Sinopsis", "poster_path": "/mx.jpg", "backdrop_path": "/fx.jpg", "release_date": "1999-03-30"})
		case strings.HasSuffix(p, "/external_ids"):
			jsonRS(w, map[string]any{"tvdb_id": tvdbZ2})
		case p == "/3/tv/1399":
			jsonRS(w, map[string]any{"id": serieZ2, "name": "Serie Falsa", "overview": "x", "first_air_date": "2011-04-17", "seasons": temporadasZ2("season_number", 0, 1, 2, 3)})
		case p == "/3/tv/2000":
			jsonRS(w, map[string]any{"id": serieCompZ2, "name": "Serie Entera", "overview": "x", "seasons": temporadasZ2("season_number", 1, 2)})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(tmdbSrv.Close)
	sonarr := &sonarrZ2{reg: map[string][]map[string]any{}}
	sonSrv := httptest.NewServer(sonarr)
	t.Cleanup(sonSrv.Close)
	radSrv := falsoArrRS(t, &altasRS{}, map[string]any{"tmdbId": peliBuscZ2})

	cli := &meta.Cliente{Base: tmdbSrv.URL, BaseImg: imgSrv.URL, Clave: "K", Idioma: "es-MX", HTTP: tmdbSrv.Client()}
	svc := solicitud.Nuevo(e.st, cli, arr.NuevoRadarr(radSrv.URL, "k", "", ""), arr.NuevoSonarr(sonSrv.URL, "k", "", ""))
	h, _ := bcrypt.GenerateFromPassword([]byte("secreto"), bcrypt.MinCost)
	uid, err := e.st.CrearCuenta(store.Cuenta{Usuario: "sofi", Hash: string(h), Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(NuevoRouter(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Auth: auth.Nuevo(string(h), e.st), Store: e.st,
		Raices: []string{t.TempDir()}, ClaveHMAC: claveTest, TMDB: cli, Solicitudes: svc, DirImg: t.TempDir(),
	}))
	t.Cleanup(srv.Close)
	e.srv = srv

	lib, _ := e.st.InsertarLibrary(store.Library{Kind: "movie", Root: "/z2"})
	tit, err := e.st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Peli Biblioteca", Year: 2000})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.st.GuardarMeta(store.Meta{TitleID: tit, TmdbID: peliBibZ2, Titulo: "Peli Biblioteca"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	admin, sofi := clienteZ01a(t), clienteZ01a(t)
	e.entrarZ01a(t, admin, "admin", "secreto")
	e.entrarZ01a(t, sofi, "sofi", "secreto")

	// get exige 200 y que el cuerpo contenga (o no) las cadenas; quien empieza por "!" no debe estar.
	get := func(cli *http.Client, ruta string, cadenas ...string) string {
		t.Helper()
		est, loc, cuerpo := e.getZ01a(t, cli, ruta)
		if est != http.StatusOK {
			t.Fatalf("GET %s: %d -> %q, se esperaba 200", ruta, est, loc)
		}
		for _, c := range cadenas {
			if has := strings.Contains(cuerpo, strings.TrimPrefix(c, "!")); has == strings.HasPrefix(c, "!") {
				t.Errorf("GET %s: %q (presente=%v)", ruta, c, has)
			}
		}
		return cuerpo
	}
	post := func(cli *http.Client, ruta string, datos url.Values, quiere int) {
		t.Helper()
		if est, loc, _ := e.postZ01a(t, cli, ruta, datos); est != quiere {
			t.Fatalf("POST %s: %d -> %q, se esperaba %d", ruta, est, loc, quiere)
		}
	}
	pedirTemporadas := func(temps ...string) url.Values {
		return url.Values{"kind": {"show"}, "tmdb_id": {strconv.Itoa(serieZ2)}, "temporada": temps}
	}
	aprobarUltima := func() {
		t.Helper()
		sols, err := e.st.SolicitudesPorEstado("pendiente")
		if err != nil || len(sols) != 1 {
			t.Fatalf("pendientes: %v, %v; se esperaba 1", sols, err)
		}
		post(admin, "/admin/solicitudes/"+strconv.FormatInt(sols[0].ID, 10)+"/aprobar", url.Values{}, http.StatusSeeOther)
	}

	// CA-1: destacados sin lo de la biblioteca, búsqueda con portadas de maku, imagen en caché y detalle.
	get(sofi, "/solicitar", "Películas en tendencia", "Peli Tendencia", "!Peli Biblioteca")
	get(sofi, "/solicitar?q=matr&parcial=1", "/solicitar/img/w342/mx.jpg", "Matrix", "!image.tmdb.org")
	get(sofi, "/solicitar/img/w342/mx.jpg")
	get(sofi, "/solicitar/img/w342/mx.jpg")
	if n := imgs.Load(); n != 1 {
		t.Fatalf("el servidor de imágenes recibió %d peticiones, se esperaba 1", n)
	}
	get(sofi, "/solicitar/movie/"+strconv.Itoa(peliBuscZ2), ">Solicitar</button>")

	// CA-2: temporadas 1 y 2 al Sonarr nuevo; después la 3 con la serie ya creada.
	rutaSerie := "/solicitar/show/" + strconv.Itoa(serieZ2)
	if cuerpo := get(sofi, rutaSerie, `value="1" checked`, `!value="0" checked`); strings.Count(cuerpo, "checked") != 1 {
		t.Errorf("solo la temporada 1 debía ir marcada")
	}
	post(sofi, "/solicitar", pedirTemporadas("1", "2"), http.StatusSeeOther)
	aprobarUltima()
	altas := sonarr.recibido("POST /api/v3/series")
	if len(altas) != 1 {
		t.Fatalf("Sonarr recibió %d altas, se esperaba 1", len(altas))
	}
	mon := map[int]bool{}
	for _, s := range altas[0]["seasons"].([]any) {
		m := s.(map[string]any)
		mon[int(m["seasonNumber"].(float64))] = m["monitored"] == true
	}
	if len(mon) != 4 || !mon[1] || !mon[2] || mon[0] || mon[3] {
		t.Fatalf("temporadas monitorizadas %v, se esperaban solo 1 y 2", mon)
	}
	sonarr.conID.Store(true)
	if cuerpo := get(sofi, rutaSerie, "Solicitada: enviada"); strings.Count(cuerpo, "disabled") != 2 {
		t.Errorf("debían ir deshabilitadas solo las temporadas 1 y 2")
	}
	post(sofi, "/solicitar", pedirTemporadas("3"), http.StatusSeeOther)
	aprobarUltima()
	cmds := sonarr.recibido("POST /api/v3/command")
	if len(sonarr.recibido("PUT /api/v3/series/7")) != 1 || len(cmds) != 1 || cmds[0]["name"] != "SeasonSearch" || cmds[0]["seasonNumber"] != float64(3) {
		t.Fatalf("PUT %v, comandos %v; se esperaba 1 PUT y un SeasonSearch de la temporada 3", sonarr.recibido("PUT /api/v3/series/7"), cmds)
	}
	if n := len(sonarr.recibido("POST /api/v3/series")); n != 1 {
		t.Fatalf("Sonarr recibió %d altas en total, se esperaba 1", n)
	}

	// CA-3: la temporada 3 sigue enviada mientras solo estén 1 y 2; el duplicado da 409 y la serie completa no ofrece formulario.
	st := e.st
	titSerie, _ := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Serie Falsa", Year: 2011})
	if err := st.GuardarMeta(store.Meta{TitleID: titSerie, TmdbID: serieZ2, Titulo: "Serie Falsa"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for n := int64(1); n <= 2; n++ {
		sea, _ := st.InsertarSeason(store.Season{TitleID: titSerie, Number: n})
		ep, _ := st.InsertarEpisode(store.Episode{SeasonID: sea, Number: 1})
		if _, err := st.InsertarFile(store.File{EpisodeID: ep, Path: "/z2/s" + strconv.FormatInt(n, 10) + ".mkv"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.MarcarDisponibles(context.Background()); err != nil {
		t.Fatalf("MarcarDisponibles: %v", err)
	}
	sols, _ := st.SolicitudesActivas("show", serieZ2)
	if len(sols) != 2 || sols[0].Estado != "disponible" || sols[1].Estado != "enviada" {
		t.Fatalf("estados %+v, se esperaba disponible (1,2) y enviada (3)", sols)
	}
	post(sofi, "/solicitar", pedirTemporadas("3"), http.StatusConflict)
	if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: uid, Kind: "show", TMDBID: serieCompZ2, Titulo: "Serie Entera", Estado: "enviada"}); err != nil {
		t.Fatal(err)
	}
	get(sofi, "/solicitar/show/"+strconv.Itoa(serieCompZ2), "No quedan temporadas por pedir.", "!Solicitar temporadas")
}
