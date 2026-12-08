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
	if r.StatusCode != 200 || !strings.Contains(cuerpo, "Tu biblioteca está vacía") {
		t.Fatalf("biblioteca vacía: %d %q", r.StatusCode, cuerpo)
	}
	peli, serie, fileP, fileE := sembrar(t, st)
	_, cuerpo = pedir(t, srv.URL+"/", ck, "")
	for _, s := range []string{"Películas", "Series", "Akira", fmt.Sprintf(`href="/title/%d"`, peli), fmt.Sprintf(`href="/title/%d"`, serie)} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("biblioteca sin %q", s)
		}
	}
	// El título con <script> sale escapado.
	if strings.Contains(cuerpo, "<script>") || !strings.Contains(cuerpo, "&lt;script&gt;") {
		t.Error("el título no está escapado")
	}
	_, cuerpo = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"jpn", "eac3", "spa", "subrip", "forced", "h264", "2 h 04 min", fmt.Sprintf(`href="/play/%d"`, fileP)} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("ficha de película sin %q", s)
		}
	}
	r, cuerpo = pedir(t, srv.URL+fmt.Sprintf("/title/%d", serie), ck, "")
	for _, s := range []string{"Temporada 1", "Weird", "1 audio · 0 subtítulos", fmt.Sprintf(`href="/play/%d"`, fileE)} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("ficha de serie sin %q (%d)", s, r.StatusCode)
		}
	}
	if japones.MatchString(cuerpo) {
		t.Error("el HTML contiene caracteres japoneses")
	}
	r, cuerpo = pedir(t, srv.URL+"/title/9999", ck, "")
	if r.StatusCode != 404 || !strings.Contains(cuerpo, ">404<") || !strings.Contains(cuerpo, "No encontramos esa página") {
		t.Errorf("título inexistente: %d", r.StatusCode)
	}
	// La ficha técnica sale del probe: pistas de audio, subtítulos y vídeo del archivo.
	_, cuerpo = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"Ficha técnica", "Vídeo", "Audio", "Subtítulos"} {
		if !strings.Contains(cuerpo, s) {
			t.Errorf("ficha técnica sin %q", s)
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
		t.Fatalf("obtenido %d -> %q", r.StatusCode, r.Header.Get("Location"))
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
		t.Fatalf("css gzip de %d bytes (>= 24 KiB)", b.Len())
	}
	t.Logf("css gzip: %d bytes", b.Len())
	if japones.MatchString(cuerpo) {
		t.Error("el CSS contiene caracteres japoneses")
	}
}

func TestBibliotecaSinClasificar(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	sembrar(t, st)
	_, cuerpo := pedir(t, srv.URL+"/", ck, "")
	if strings.Contains(cuerpo, "Sin clasificar") {
		t.Error("sección Sin clasificar sin títulos")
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
	i, j := strings.Index(cuerpo, "Sin clasificar"), strings.Index(cuerpo, "raro_archivo")
	if i < 0 || j < i || strings.Index(cuerpo, "Akira") > i || !strings.Contains(cuerpo, fmt.Sprintf(`href="/title/%d"`, id)) {
		t.Errorf("sección mal formada: %d %d", i, j)
	}
}

// sembrarMeta identifica un título con metadatos; con imgs marca el póster como descargado.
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
		t.Error("falta el póster de la película con identificada")
	}
	if strings.Contains(c, fmt.Sprintf("/img/%d/", serie)) {
		t.Error("la serie sin imágenes no debe llevar <img>")
	}
	// Sin fechas de archivo, ni "Continuar viendo" ni "Añadido recientemente".
	if strings.Contains(c, "Continuar viendo") || strings.Contains(c, "Añadido recientemente") {
		t.Error("filas que no corresponden")
	}
	if !strings.Contains(c, "genero=Drama") {
		t.Error("faltan los géneros como filtros")
	}

	// Con mtime y progreso aparecen las dos filas.
	if err := st.ActualizarFile(fileP, 1, 500); err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileP, 100, 7440); err != nil {
		t.Fatal(err)
	}
	_, c = pedir(t, srv.URL+"/", ck, "")
	for _, s := range []string{"Continuar viendo", "Añadido recientemente", fmt.Sprintf(`/img/%d/fondo.jpg`, peli)} {
		if !strings.Contains(c, s) {
			t.Errorf("portada sin %q", s)
		}
	}

	// Búsqueda por nombre original, sin acentos ni mayúsculas, y por archivo base.
	_, c = pedir(t, srv.URL+"/buscar?q=ORIGINAL", ck, "")
	if !strings.Contains(c, "Akira (ES)") || strings.Contains(c, "Lain") || strings.Contains(c, "Añadido recientemente") {
		t.Error("?q= no filtra")
	}
	_, c = pedir(t, srv.URL+"/buscar?genero=animacion", ck, "")
	if !strings.Contains(c, "Akira (ES)") || strings.Contains(c, ">Lain") {
		t.Error("?genero= no filtra")
	}
	_, c = pedir(t, srv.URL+"/buscar?q=zzz", ck, "")
	if !strings.Contains(c, "0 resultados") {
		t.Error("sin resultados")
	}
}

func TestFichaMetadatosYBotonPrincipal(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	peli, serie, fileP, fileE := sembrar(t, st)
	sembrarMeta(t, st, peli, store.Meta{Titulo: "Akira ES", Original: "Akira", Descripcion: "Neo-Tokio en ruinas.", Generos: "Animación, Ciencia ficción", Nota: 8.1, Anio: 1988, Minutos: 100}, true)

	_, c := pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"Akira ES", "Neo-Tokio en ruinas.", "genero=Animaci", "1 h 40 min", "8.1/10", fmt.Sprintf(`/img/%d/fondo.jpg`, peli), ">Reproducir<"} {
		if !strings.Contains(c, s) {
			t.Errorf("ficha sin %q", s)
		}
	}
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileP, 125, 7440); err != nil {
		t.Fatal(err)
	}
	_, c = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	if !strings.Contains(c, "Continuar (2:05)") {
		t.Error("falta el botón Continuar")
	}

	// Serie de dos temporadas: el primer episodio sin ver es el principal.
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
	for _, s := range []string{"Temporada 1", "Temporada 2", `id="temporada-2"`, "Weird", "Lo nuevo", "Visto", fmt.Sprintf(`href="/play/%d" aria-label="Reproducir episodio 1">`, file2), "dp-seg", "1 de 1 vistos"} {
		if !strings.Contains(c, s) {
			t.Errorf("ficha de serie sin %q", s)
		}
	}
	if strings.Contains(c, "<img") {
		t.Error("serie sin identificar con <img>")
	}
	if i := strings.Index(c, `mk-ficha-texto`); i < 0 || !strings.Contains(c[i:], fmt.Sprintf(`href="/play/%d"`, file2)) {
		t.Error("botón principal mal elegido")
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
			t.Errorf("%s: sin caché larga: %q", f, r.Header.Get("Cache-Control"))
		}
	}
}

// TestSinJaponesNiExternoEnLaUI revisa los fuentes propios de la UI (CSS, JS sin vendor, plantillas).
func TestSinJaponesNiExternoEnLaUI(t *testing.T) {
	for _, patron := range []string{"assets/static/*.css", "assets/static/*.js", "ui/*.templ"} {
		archivos, err := filepath.Glob(patron)
		if err != nil || len(archivos) == 0 {
			t.Fatalf("%s: %v (%d archivos)", patron, err, len(archivos))
		}
		for _, a := range archivos {
			b, err := os.ReadFile(a)
			if err != nil {
				t.Fatal(err)
			}
			if japones.Match(b) {
				t.Errorf("%s contiene caracteres japoneses", a)
			}
		}
	}
	b, err := os.ReadFile("assets/static/maku.css")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(b, []byte("http://")) || bytes.Contains(b, []byte("https://")) {
		t.Error("maku.css contiene URLs externas")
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
	// Héroe desde "Continuar viendo": nombre localizado en el héroe y en la tarjeta, botón hacia el reproductor.
	if !strings.Contains(c, `id="t-heroe"`) || !strings.Contains(c, fmt.Sprintf(`href="/play/%d"`, fileP)) || !strings.Contains(c, "Akira (ES)") {
		t.Error("falta el héroe con Continuar")
	}
	if strings.Contains(c, ">Akira<") {
		t.Error("Continuar viendo muestra el nombre base y no el localizado")
	}
	// La serie no tiene póster: carátula generativa a1..a10 determinista por ID.
	if !strings.Contains(c, fmt.Sprintf(`dp-poster p23 a%d`, serie%10+1)) {
		t.Error("falta la carátula generativa")
	}
	// Con filtro no hay héroe; sin coincidencias, estado vacío.
	_, c = pedir(t, srv.URL+"/buscar?q=zzz", ck, "")
	if strings.Contains(c, `id="t-heroe"`) || !strings.Contains(c, "No encontramos nada") {
		t.Error("búsqueda sin resultados mal resuelta")
	}
}

func TestFichaSerieContinuarYEnCurso(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	_, serie, _, fileE := sembrar(t, st)
	if err := st.GuardarProgreso(perfilAdmin(t, st), fileE, 600, 1500); err != nil {
		t.Fatal(err)
	}
	_, c := pedir(t, srv.URL+fmt.Sprintf("/title/%d", serie), ck, "")
	for _, s := range []string{"Continuar T1:E1", "En curso · quedan 15 min", "dp-prog"} {
		if !strings.Contains(c, s) {
			t.Errorf("ficha de serie en curso sin %q", s)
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
	for _, s := range []string{"Piloto TMDB", "Una descripción larga.", fmt.Sprintf(`/img/%d/ep/1x1.jpg`, serie), `loading="lazy"`, "1 audio · 0 subtítulos"} {
		if !strings.Contains(c, s) {
			t.Errorf("ficha de serie sin %q", s)
		}
	}
	if strings.Contains(c, "Reparto") || strings.Contains(c, "Weird") {
		t.Error("serie sin reparto mostrando Reparto, o con el nombre viejo")
	}
	_, c = pedir(t, srv.URL+fmt.Sprintf("/title/%d", peli), ck, "")
	for _, s := range []string{"Reparto", "Mitsuo Iwata", "Kaneda", "MKV"} {
		if !strings.Contains(c, s) {
			t.Errorf("ficha de película sin %q", s)
		}
	}
	if strings.Contains(c, "matroska") {
		t.Error("muestra el contenedor crudo")
	}
}

// El pie de las páginas lleva la atribución que exigen los términos de la API de TMDB.
func TestPieAtribucionTMDB(t *testing.T) {
	srv, ck, _, _ := entornoFile(t)
	_, c := pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, "This product uses the") || !strings.Contains(c, "API but is not endorsed or certified by TMDB.") {
		t.Error("falta la atribución de TMDB en el pie")
	}
}
