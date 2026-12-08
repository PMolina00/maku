package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// estadoLista devuelve si la ficha marca el título como guardado y si el inicio muestra la fila "Mi lista".
func estadoLista(t *testing.T, e entornoPerfiles, ck *http.Cookie) (ficha, inicio bool) {
	t.Helper()
	_, cuerpo := pedir(t, fmt.Sprintf("%s/title/%d", e.srv.URL, e.title), ck, "")
	ficha = strings.Contains(cuerpo, `aria-pressed="true"`) && strings.Contains(cuerpo, "En mi lista")
	_, cuerpo = pedir(t, e.srv.URL+"/", ck, "")
	inicio = strings.Contains(cuerpo, "s-mi-lista")
	return ficha, inicio
}

// CA-3: con el perfil activo A, el POST agrega, la ficha y el inicio lo reflejan, y un segundo POST lo quita.
func TestAceptacionListaPerfilActivoPorHTTP(t *testing.T) {
	e := entornoDosPerfiles(t)
	ruta := fmt.Sprintf("%s/title/%d/lista", e.srv.URL, e.title)
	publicar(t, ruta, e.ckA, url.Values{})
	if f, i := estadoLista(t, e, e.ckA); !f || !i {
		t.Errorf("tras agregar: ficha=%v inicio=%v, quería true true", f, i)
	}
	publicar(t, ruta, e.ckA, url.Values{})
	if f, i := estadoLista(t, e, e.ckA); f || i {
		t.Errorf("tras quitar: ficha=%v inicio=%v, quería false false", f, i)
	}
}

// CA-4: lo agregado por A no se ve en otro perfil de la cuenta ni en otra cuenta.
func TestAceptacionListaAisladaPorPerfilYCuenta(t *testing.T) {
	e := entornoDosPerfiles(t)
	publicar(t, fmt.Sprintf("%s/title/%d/lista", e.srv.URL, e.title), e.ckA, url.Values{})
	if f, i := estadoLista(t, e, e.ckA); !f || !i {
		t.Fatalf("A debía ver el título: ficha=%v inicio=%v", f, i)
	}
	for nombre, ck := range map[string]*http.Cookie{"B": e.ckB, "otra cuenta": e.ckO} {
		if f, i := estadoLista(t, e, ck); f || i {
			t.Errorf("%s: ficha=%v inicio=%v, quería false false", nombre, f, i)
		}
	}
}
