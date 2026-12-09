package web

import (
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
)

var japones = regexp.MustCompile(`[\x{3040}-\x{30FF}\x{4E00}-\x{9FFF}]`)

func sembrar(t *testing.T, st *store.Store) (peli, serie, fileP, fileE int64) {
	t.Helper()
	ok := func(id int64, err error) int64 {
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	lib := ok(st.InsertarLibrary(store.Library{Kind: "movie", Root: "/r"}))
	peli = ok(st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "Akira", Year: 1988}))
	fileP = ok(st.InsertarFile(store.File{TitleID: peli, Path: "/r/a.mkv", Container: "matroska", Duration: 7440}))
	for _, s := range []store.Stream{
		{FileID: fileP, Idx: 0, Type: "v", Codec: "h264", Profile: "High"},
		{FileID: fileP, Idx: 1, Type: "a", Codec: "eac3", Lang: "jpn", Channels: 6},
		{FileID: fileP, Idx: 2, Type: "s", Codec: "subrip", Lang: "spa", Forced: true},
	} {
		ok(st.InsertarStream(s))
	}
	serie = ok(st.InsertarTitle(store.Title{LibraryID: lib, Kind: "show", Name: "Lain <script>alert(1)</script>"}))
	temp := ok(st.InsertarSeason(store.Season{TitleID: serie, Number: 1}))
	ep := ok(st.InsertarEpisode(store.Episode{SeasonID: temp, Number: 1, Name: "Weird"}))
	fileE = ok(st.InsertarFile(store.File{EpisodeID: ep, Path: "/r/e.mkv", Container: "matroska", Duration: 1500}))
	ok(st.InsertarStream(store.Stream{FileID: fileE, Idx: 1, Type: "a", Codec: "aac", Lang: "eng"}))
	return
}

func TestBibliotecaYFicha(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	r, cuerpo := pedir(t, srv.URL+"/", ck, "")
	if r.StatusCode != 200 || !strings.Contains(cuerpo, "Your library is empty") {
		t.Fatalf("empty library: %d %q", r.StatusCode, cuerpo)
	}
	peli, serie, fileP, fileE := sembrar(t, st)
	_, cuerpo = pedir(t, srv.URL+"/", ck, "")
	for _, s := range []string{"Movies", "Series", "Akira", fmt.Sprintf(`href="/title/%d"`, peli), fmt.Sprintf(`href="/title/%d"`, serie)} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("library without %q", s)
		}
	}
	// The title with <script> is escaped.
	if strings.Contains(cuerpo, "<script>") || !strings.Contains(cuerpo, "&lt;script&gt;") {
		t.Error("the title is not escaped")
	}
	_, cuerpo = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"jpn", "eac3", "spa", "subrip", "forced", "h264", "2 h 04 min", fmt.Sprintf(`href="/play/%d"`, fileP)} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("movie page without %q", s)
		}
	}
	r, cuerpo = pedir(t, srv.URL+fmt.Sprintf("/title/%d", serie), ck, "")
	for _, s := range []string{"Season 1", "Weird", "1 audio track · 0 subtitles", fmt.Sprintf(`href="/play/%d"`, fileE)} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("series page without %q (%d)", s, r.StatusCode)
		}
	}
	if japones.MatchString(cuerpo) {
		t.Error("the HTML contains Japanese characters")
	}
	r, cuerpo = pedir(t, srv.URL+"/title/9999", ck, "")
	if r.StatusCode != 404 || !strings.Contains(cuerpo, ">404<") || !strings.Contains(cuerpo, "We couldn&#39;t find that page") {
		t.Errorf("nonexistent title: %d", r.StatusCode)
	}
	// The technical sheet comes from the probe: the file's audio, subtitle and video tracks.
	_, cuerpo = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"Technical details", "Video", "Audio", "Subtitles"} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("technical sheet without %q", s)
		}
	}
}

func TestBibliotecaSinSesionRedirige(t *testing.T) {
	srv, _, _, _ := entornoFile(t)
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 303 || r.Header.Get("Location") != "/login" {
		t.Fatalf("got %d -> %q", r.StatusCode, r.Header.Get("Location"))
	}
}

func TestCSSServidoYLigero(t *testing.T) {
	srv, _, _, _ := entornoFile(t)
	r, cuerpo := pedir(t, srv.URL+assets.URLCSS, nil, "")
	if r.StatusCode != 200 || !strings.Contains(r.Header.Get("Content-Type"), "css") {
		t.Fatalf("css: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	_, _ = io.WriteString(zw, cuerpo)
	zw.Close()
	if b.Len() >= 24<<10 {
		t.Fatalf("css gzip of %d bytes (>= 24 KiB)", b.Len())
	}
	t.Logf("css gzip: %d bytes", b.Len())
	if japones.MatchString(cuerpo) {
		t.Error("the CSS contains Japanese characters")
	}
}

func TestBibliotecaSinClasificar(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	sembrar(t, st)
	_, cuerpo := pedir(t, srv.URL+"/", ck, "")
	if strings.Contains(cuerpo, "Unclassified") {
		t.Error("Uncategorized section without titles")
	}
	lib, err := st.AsegurarLibrary("/otra", "mixta")
	if err != nil {
		t.Fatal(err)
	}
	id, err := st.AsegurarTitleSinClasificar(lib, "raro_archivo", "")
	if err != nil {
		t.Fatal(err)
	}
	_, cuerpo = pedir(t, srv.URL+"/", ck, "")
	i, j := strings.Index(cuerpo, "Unclassified"), strings.Index(cuerpo, "raro_archivo")
	if i < 0 || j < i || strings.Index(cuerpo, "Akira") > i || !strings.Contains(cuerpo, fmt.Sprintf(`href="/title/%d"`, id)) {
		t.Errorf("malformed section: %d %d", i, j)
	}
}

// sembrarMeta identifies a title with metadata; with imgs it marks the poster as downloaded.
func sembrarMeta(t *testing.T, st *store.Store, id int64, m store.Meta, imgs bool) {
	t.Helper()
	m.TitleID = id
	if err := st.GuardarMeta(m, time.Now()); err != nil {
		t.Fatal(err)
	}
	if imgs {
		if err := st.MarcarImagenes(id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPortadaPostersRecientesYFiltros(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, serie, fileP, _ := sembrar(t, st)
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira (ES)", Original: "Akira Original", Generos: "Animación, Ciencia ficción", Nota: 8.1, Anio: 1988}, true)
	sembrarMeta(t, st, serie, store.Meta{Titulo: "Lain", Generos: "Drama"}, false)

	_, c := pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, fmt.Sprintf(`src="/img/%d/poster.jpg"`, peli)) || !strings.Contains(c, `loading="lazy"`) || !strings.Contains(c, "8.1/10") {
		t.Error("missing the poster of the identified movie")
	}
	if strings.Contains(c, fmt.Sprintf("/img/%d/", serie)) {
		t.Error("the series without images must not carry <img>")
	}
	// Without file dates, neither "Continue watching" nor "Recently added".
	if strings.Contains(c, "Continue watching") || strings.Contains(c, "Recently added") {
		t.Error("rows that do not match")
	}
	if !strings.Contains(c, "genero=Drama") {
		t.Error("missing the genres as filters")
	}

	// With mtime and progress both rows appear.
	if err := st.ActualizarFile(fileP, 1, 500); err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileP, 100, 7440); err != nil {
		t.Fatal(err)
	}
	_, c = pedir(t, srv.URL+"/", ck, "")
	for _, s := range []string{"Continue watching", "Recently added", fmt.Sprintf(`/img/%d/fondo.jpg`, peli)} {
		if !strings.Contains(c, s) {
			t.Errorf("home page without %q", s)
		}
	}

	// Search by original name, ignoring accents and case, and by base file.
	_, c = pedir(t, srv.URL+"/buscar?q=ORIGINAL", ck, "")
	if !strings.Contains(c, "Akira (ES)") || strings.Contains(c, "Lain") || strings.Contains(c, "Recently added") {
		t.Error("?q= does not filter")
	}
	_, c = pedir(t, srv.URL+"/buscar?genero=animacion", ck, "")
	if !strings.Contains(c, "Akira (ES)") || strings.Contains(c, ">Lain") {
		t.Error("?genero= does not filter")
	}
	_, c = pedir(t, srv.URL+"/buscar?q=zzz", ck, "")
	if !strings.Contains(c, "0 results") {
		t.Error("no results")
	}
}

func TestFichaMetadatosYBotonPrincipal(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, serie, fileP, fileE := sembrar(t, st)
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira ES", Original: "Akira", Descripcion: "Neo-Tokio en ruinas.", Generos: "Animación, Ciencia ficción", Nota: 8.1, Anio: 1988, Minutos: 100}, true)

	_, c := pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"Akira ES", "Neo-Tokio en ruinas.", "genero=Animaci", "1 h 40 min", "8.1/10", fmt.Sprintf(`/img/%d/fondo.jpg`, peli), ">Play<"} {
		if !strings.Contains(c, s) {
			t.Errorf("title page without %q", s)
		}
	}
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileP, 125, 7440); err != nil {
		t.Fatal(err)
	}
	_, c = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	if !strings.Contains(c, "Resume (2:05)") {
		t.Error("missing the Continue button")
	}

	// Two-season series: the first unwatched episode is the main one.
	s2 := func(id int64, err error) int64 {
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	temp2 := s2(st.InsertarSeason(store.Season{TitleID: serie, Number: 2}))
	ep2 := s2(st.InsertarEpisode(store.Episode{SeasonID: temp2, Number: 1, Name: "Lo nuevo"}))
	file2 := s2(st.InsertarFile(store.File{EpisodeID: ep2, Path: "/r/e2.mkv", Duration: 1500}))
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileE, 1490, 1500); err != nil {
		t.Fatal(err)
	}
	_, c = pedir(t, srv.URL+fmt.Sprintf("/title/%d", serie), ck, "")
	for _, s := range []string{"Season 1", "Season 2", `id="temporada-2"`, "Weird", "Lo nuevo", "Watched", fmt.Sprintf(`href="/play/%d" aria-label="Play episode 1">`, file2), "dp-seg", "1 of 1 watched"} {
		if !strings.Contains(c, s) {
			t.Errorf("series page without %q", s)
		}
	}
	if strings.Contains(c, "<img") {
		t.Error("unidentified series with <img>")
	}
	if i := strings.Index(c, `mk-ficha-texto`); i < 0 || !strings.Contains(c[i:], fmt.Sprintf(`href="/play/%d"`, file2)) {
		t.Error("main button badly chosen")
	}
}

func TestFuentesServidasSinSesion(t *testing.T) {
	srv, _, _, _ := entornoFile(t)
	for _, f := range []string{"bigshoulders", "mplus1", "mplus1code", "dotgothic16", "sairastencil"} {
		r, cuerpo := pedir(t, srv.URL+"/assets/fonts/"+f+".woff2", nil, "")
		if r.StatusCode != 200 || r.Header.Get("Content-Type") != "font/woff2" || len(cuerpo) == 0 {
			t.Errorf("%s: %d %q", f, r.StatusCode, r.Header.Get("Content-Type"))
		}
		if !strings.Contains(r.Header.Get("Cache-Control"), "immutable") {
			t.Errorf("%s: no long cache: %q", f, r.Header.Get("Cache-Control"))
		}
	}
}

// TestSinJaponesNiExternoEnLaUI checks the UI's own sources (CSS, JS without vendor, templates).
func TestSinJaponesNiExternoEnLaUI(t *testing.T) {
	for _, patron := range []string{"assets/static/*.css", "assets/static/*.js", "ui/*.templ"} {
		archivos, err := filepath.Glob(patron)
		if err != nil || len(archivos) == 0 {
			t.Fatalf("%s: %v (%d files)", patron, err, len(archivos))
		}
		for _, a := range archivos {
			b, err := os.ReadFile(a)
			if err != nil {
				t.Fatal(err)
			}
			if japones.Match(b) {
				t.Errorf("%s contains Japanese characters", a)
			}
		}
	}
	b, err := os.ReadFile("assets/static/maku.css")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("http://")) || bytes.Contains(b, []byte("https://")) {
		t.Error("maku.css contains external URLs")
	}
}

func TestInicioHeroeCaratulaYBuscarVacio(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, serie, fileP, _ := sembrar(t, st)
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira (ES)", Generos: "Animación"}, true)
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileP, 100, 7440); err != nil {
		t.Fatal(err)
	}

	_, c := pedir(t, srv.URL+"/", ck, "")
	// Hero from "Continue watching": localized name in the hero and the card, button to the player.
	if !strings.Contains(c, `id="t-heroe"`) || !strings.Contains(c, fmt.Sprintf(`href="/play/%d"`, fileP)) || !strings.Contains(c, "Akira (ES)") {
		t.Error("missing the hero with Continue")
	}
	if strings.Contains(c, ">Akira<") {
		t.Error("Continue watching shows the base name and not the localized one")
	}
	// The series has no poster: generative cover a1..a10, deterministic by ID.
	if !strings.Contains(c, fmt.Sprintf(`dp-poster p23 a%d`, serie%10+1)) {
		t.Error("missing the generative cover")
	}
	// With a filter there is no hero; without matches, empty state.
	_, c = pedir(t, srv.URL+"/buscar?q=zzz", ck, "")
	if strings.Contains(c, `id="t-heroe"`) || !strings.Contains(c, "Nothing found") {
		t.Error("search without results badly resolved")
	}
}

func TestFichaSerieContinuarYEnCurso(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	_, serie, _, fileE := sembrar(t, st)
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileE, 600, 1500); err != nil {
		t.Fatal(err)
	}
	_, c := pedir(t, srv.URL+fmt.Sprintf("/title/%d", serie), ck, "")
	for _, s := range []string{"Resume S1:E1", "In progress · 15 min left", "dp-prog"} {
		if !strings.Contains(c, s) {
			t.Errorf("ongoing series page without %q", s)
		}
	}
}

func TestFichaEpisodiosRepartoYNombresLegibles(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, serie, _, _ := sembrar(t, st)
	sembrarMeta(t, st, serie, store.Meta{Titulo: "Serie TMDB", Descripcion: "x"}, false)
	if err := st.GuardarEpisodio(serie, 1, 1, store.EpisodioMeta{Titulo: "Piloto TMDB", Descripcion: "Una descripción larga.", Miniatura: true}, time.Now()); err != nil {
		t.Fatal(err)
	}
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira ES"}, false)
	if err := st.GuardarReparto(peli, []store.Actor{{Nombre: "Mitsuo Iwata", Personaje: "Kaneda"}}, time.Now()); err != nil {
		t.Fatal(err)
	}

	_, c := pedir(t, srv.URL+fmt.Sprintf("/title/%d", serie), ck, "")
	for _, s := range []string{"Piloto TMDB", "Una descripción larga.", fmt.Sprintf(`/img/%d/ep/1x1.jpg`, serie), `loading="lazy"`, "1 audio track · 0 subtitles"} {
		if !strings.Contains(c, s) {
			t.Errorf("series page without %q", s)
		}
	}
	if strings.Contains(c, "Cast") || strings.Contains(c, "Weird") {
		t.Error("series without cast showing Cast, or with the old name")
	}
	_, c = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"Cast", "Mitsuo Iwata", "Kaneda", "MKV"} {
		if !strings.Contains(c, s) {
			t.Errorf("movie page without %q", s)
		}
	}
	if strings.Contains(c, "matroska") {
		t.Error("shows the raw container")
	}
}

// The page footer carries the attribution required by the TMDB API terms.
func TestPieAtribucionTMDB(t *testing.T) {
	srv, ck, _, _ := entornoFile(t)
	_, c := pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, "This product uses the") || !strings.Contains(c, "API but is not endorsed or certified by TMDB.") {
		t.Error("missing the TMDB attribution in the footer")
	}
}
