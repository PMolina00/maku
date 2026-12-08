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
		t.Fatalf("respuesta %d a %q", r.StatusCode, r.Header.Get("Location"))
	}
	perfil := perfilAdmin(t, st)
	if en, _ := st.EnLista(perfil, id); !en {
		t.Fatal("debía quedar en la lista")
	}
	_, c := pedir(t, srv.URL+"/", ck, "")
	if !strings.Contains(c, "Mi lista") {
		t.Error("la portada no tiene la fila Mi lista")
	}
	_, c = pedir(t, srv.URL+"/title/"+itoa64(id), ck, "")
	if !strings.Contains(c, `aria-pressed="true"`) || !strings.Contains(c, "En mi lista") {
		t.Error("la ficha no marca el título como guardado")
	}
	r, _ = publicar(t, ruta, ck, url.Values{"volver": {"//malo.com"}})
	if r.Header.Get("Location") != "/title/"+itoa64(id) {
		t.Errorf("destino inseguro aceptado: %q", r.Header.Get("Location"))
	}
	if en, _ := st.EnLista(perfil, id); en {
		t.Error("alternar de nuevo debía quitarlo")
	}
	_, c = pedir(t, srv.URL+"/", ck, "")
	if strings.Contains(c, "s-mi-lista") {
		t.Error("la fila no debe aparecer vacía")
	}
}

func TestListaSesionYOrigen(t *testing.T) {
	srv, ck, _, st, id := entornoIdentificar(t, false)
	ruta := srv.URL + "/title/" + itoa64(id) + "/lista"
	if r, _ := publicar(t, ruta, nil, url.Values{}); r.StatusCode != 303 || !strings.Contains(r.Header.Get("Location"), "/login") {
		t.Errorf("sin sesión: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r, _ := publicarOrigen(t, ruta, ck, "http://otro.example")
	if r.StatusCode != 403 {
		t.Errorf("origen cruzado: %d", r.StatusCode)
	}
	if en, _ := st.EnLista(perfilAdmin(t, st), id); en {
		t.Error("no debía cambiar nada")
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
