package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestListaAlternaYAparece(t *testing.T) {
	srv, ck, _, st, id := entornoIdentificar(t, false)
	ruta := srv.URL + "/title/" + itoa64(id) + "/lista"
	r, _ := publicar(t, ruta, ck, url.Values{})
	if r.StatusCode != 303 || r.Header.Get("Location") != "/title/"+itoa64(id) {
		t.Fatalf("response %d to %q", r.StatusCode, r.Header.Get("Location"))
	}
	perfil := perfilAdmin(t, st)
	if en, _ := st.EnLista(perfil, id); !en {
		t.Fatal("should have stayed in the list")
	}
	_, c := pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, "My list") {
		t.Error("the home page has no My list row")
	}
	_, c = pedir(t, srv.URL+"/title/"+itoa64(id), ck, "")
	if !strings.Contains(c, `aria-pressed="true"`) || !strings.Contains(c, "In my list") {
		t.Error("the title page does not mark the title as saved")
	}
	r, _ = publicar(t, ruta, ck, url.Values{"volver": {"//malo.com"}})
	if r.Header.Get("Location") != "/title/"+itoa64(id) {
		t.Errorf("unsafe destination accepted: %q", r.Header.Get("Location"))
	}
	if en, _ := st.EnLista(perfil, id); en {
		t.Error("toggling again should remove it")
	}
	_, c = pedir(t, srv.URL+"/", ck, "")
	if strings.Contains(c, "s-my-list") {
		t.Error("the row must not appear empty")
	}
}

func TestListaSesionYOrigen(t *testing.T) {
	srv, ck, _, st, id := entornoIdentificar(t, false)
	ruta := srv.URL + "/title/" + itoa64(id) + "/lista"
	if r, _ := publicar(t, ruta, nil, url.Values{}); r.StatusCode != 303 || !strings.Contains(r.Header.Get("Location"), "/login") {
		t.Errorf("without a session: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r, _ := publicarOrigen(t, ruta, ck, "http://otro.example")
	if r.StatusCode != 403 {
		t.Errorf("cross origin: %d", r.StatusCode)
	}
	if en, _ := st.EnLista(perfilAdmin(t, st), id); en {
		t.Error("nothing should have changed")
	}
}

func publicarOrigen(t *testing.T, ruta string, ck *http.Cookie, origen string) (*http.Response, string) {
	t.Helper()
	req, _ := http.NewRequest("POST", ruta, strings.NewReader(""))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origen)
	req.AddCookie(ck)
	cli := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := cli.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	return r, ""
}
