package web

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/store"
)

func postProgreso(t *testing.T, url string, ck *http.Cookie, cuerpo string) int {
	req, _ := http.NewRequest("POST", url, strings.NewReader(cuerpo))
	if ck != nil {
		req.AddCookie(ck)
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode
}

// perfilAdmin returns admin's first profile, the one NuevaSesion sets.
func perfilAdmin(t *testing.T, st *store.Store) int64 {
	t.Helper()
	c, _, err := st.CuentaPorUsuario("admin")
	if err != nil {
		t.Fatal(err)
	}
	ps, err := st.PerfilesDe(c.ID)
	if err != nil || len(ps) == 0 {
		t.Fatalf("admin profiles: %v, %v", ps, err)
	}
	return ps[0].ID
}

func TestAPIProgresoYPaginas(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	_, _, fileP, _ := sembrar(t, st)
	u := func(id int64) string { return fmt.Sprintf("%s/api/progreso/%d", srv.URL, id) }
	if c := postProgreso(t, u(fileP), ck, `{"posicion":120,"duracion":7440}`); c != 204 {
		t.Fatalf("want 204, got %d", c)
	}
	if c := postProgreso(t, u(9999), ck, `{"posicion":1,"duracion":2}`); c != 404 {
		t.Errorf("want 404, got %d", c)
	}
	for _, mal := range []string{`no json`, `{"posicion":-1,"duracion":10}`, `{"posicion":1e999,"duracion":10}`} {
		if c := postProgreso(t, u(fileP), ck, mal); c != 400 {
			t.Errorf("%q: want 400, got %d", mal, c)
		}
	}
	if c := postProgreso(t, u(fileP), nil, `{"posicion":1,"duracion":2}`); c == 204 {
		t.Error("without a session it must not pass")
	}
	_, inicio := pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(inicio, "Continue watching") || !strings.Contains(inicio, fmt.Sprintf("/play/%d", fileP)) {
		t.Error("the home page must show Continue watching")
	}
	_, play := pedir(t, fmt.Sprintf("%s/play/%d", srv.URL, fileP), ck, "")
	if !strings.Contains(play, `data-pos="120"`) {
		t.Error("/play without data-pos")
	}
	// Watched: it leaves Continue and the title page marks it.
	postProgreso(t, u(fileP), ck, `{"posicion":7000,"duracion":7440}`)
	_, inicio = pedir(t, srv.URL+"/", ck, "")
	if strings.Contains(inicio, "Continue watching") {
		t.Error("without pending progress there must be no section")
	}
}

func TestSiguienteEpisodioEnPlay(t *testing.T) {
	srv, ck, _, st := entornoFile(t)
	_, _, _, fileE := sembrar(t, st)
	f, _ := st.ObtenerFile(fileE)
	ep, _ := st.ObtenerEpisode(f.EpisodeID)
	e2, err := st.InsertarEpisode(store.Episode{SeasonID: ep.SeasonID, Number: 2})
	if err != nil {
		t.Fatal(err)
	}
	f2, err := st.InsertarFile(store.File{EpisodeID: e2, Path: "/r/e2.mkv", Duration: 1500})
	if err != nil {
		t.Fatal(err)
	}
	_, play := pedir(t, fmt.Sprintf("%s/play/%d", srv.URL, fileE), ck, "")
	if !strings.Contains(play, fmt.Sprintf(`data-siguiente="/play/%d"`, f2)) {
		t.Error("missing data-siguiente")
	}
}
