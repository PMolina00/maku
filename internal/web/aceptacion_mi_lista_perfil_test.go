package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// estadoLista reports whether the title page marks the title as saved and whether the home page shows the "My list" row.
func estadoLista(t *testing.T, e entornoPerfiles, ck *http.Cookie) (ficha, inicio bool) {
	t.Helper()
	_, cuerpo := pedir(t, fmt.Sprintf("%s/title/%d", e.srv.URL, e.title), ck, "")
	ficha = strings.Contains(cuerpo, `aria-pressed="true"`) && strings.Contains(cuerpo, "In my list")
	_, cuerpo = pedir(t, e.srv.URL+"/", ck, "")
	inicio = strings.Contains(cuerpo, "s-my-list")
	return ficha, inicio
}

// With active profile A, the POST adds the title, the title page and home reflect it, and a second POST removes it.
func TestAceptacionListaPerfilActivoPorHTTP(t *testing.T) {
	e := entornoDosPerfiles(t)
	ruta := fmt.Sprintf("%s/title/%d/lista", e.srv.URL, e.title)
	publicar(t, ruta, e.ckA, url.Values{})
	if f, i := estadoLista(t, e, e.ckA); !f || !i {
		t.Errorf("after adding: title page=%v home=%v, want true true", f, i)
	}
	publicar(t, ruta, e.ckA, url.Values{})
	if f, i := estadoLista(t, e, e.ckA); f || i {
		t.Errorf("after removing: title page=%v home=%v, want false false", f, i)
	}
}

// What A adds is not visible in another profile of the account nor in another account.
func TestAceptacionListaAisladaPorPerfilYCuenta(t *testing.T) {
	e := entornoDosPerfiles(t)
	publicar(t, fmt.Sprintf("%s/title/%d/lista", e.srv.URL, e.title), e.ckA, url.Values{})
	if f, i := estadoLista(t, e, e.ckA); !f || !i {
		t.Fatalf("A should see the title: title page=%v home=%v", f, i)
	}
	for nombre, ck := range map[string]*http.Cookie{"B": e.ckB, "otra cuenta": e.ckO} {
		if f, i := estadoLista(t, e, ck); f || i {
			t.Errorf("%s: title page=%v home=%v, want false false", nombre, f, i)
		}
	}
}
