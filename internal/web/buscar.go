package web

import (
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

const (
	consultaMax   = 100 // maximum characters of q
	sugerenciaMax = 8   // rows of the floating panel of the search bar
)

var sinAcentos = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "ö", "o", "ú", "u", "ù", "u", "û", "u", "ü", "u",
	"ñ", "n", "ç", "c")

// normaliza lowercases and strips Spanish accents so searches ignore them.
func normaliza(s string) string { return sinAcentos.Replace(strings.ToLower(s)) }

// recortar trims spaces and limits to n characters.
func recortar(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		s = strings.TrimSpace(string(r[:n]))
	}
	return s
}

func palabras(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// rangoBusqueda scores a title against the normalized query: 0 if any name starts with it,
// 1 if each query word starts a word of some name, 2 if it only contains it; -1 if it does not match.
func rangoBusqueda(t store.TituloLista, nq string, qs []string) int {
	campos := []string{normaliza(t.Nombre), normaliza(t.Base), normaliza(t.Original)}
	todo := strings.Join(campos, "\n")
	for _, w := range qs {
		if !strings.Contains(todo, w) {
			return -1
		}
	}
	var ps []string
	for _, c := range campos {
		if strings.HasPrefix(c, nq) {
			return 0
		}
		ps = append(ps, palabras(c)...)
	}
	for _, w := range qs {
		if !slices.ContainsFunc(ps, func(p string) bool { return strings.HasPrefix(p, w) }) {
			return 2
		}
	}
	return 1
}

// buscarTitulos filters by text (each word must appear, ignoring case and accents, in the name,
// the base name or the original title) and by genre. With text it sorts by relevance, then alphabetically;
// without text it keeps the order received.
func buscarTitulos(todos []store.TituloLista, q, genero string) []store.TituloLista {
	nq, ng := normaliza(strings.Join(strings.Fields(q), " ")), normaliza(genero)
	qs := strings.Fields(nq)
	type res struct {
		t    store.TituloLista
		rang int
		nom  string
	}
	var rs []res
	for _, t := range todos {
		if ng != "" && !slices.ContainsFunc(ui.ListaGeneros(t.Generos), func(g string) bool { return normaliza(g) == ng }) {
			continue
		}
		r := res{t: t}
		if len(qs) > 0 {
			if r.rang = rangoBusqueda(t, nq, qs); r.rang < 0 {
				continue
			}
			r.nom = normaliza(t.Nombre)
		}
		rs = append(rs, r)
	}
	if len(qs) > 0 {
		sort.SliceStable(rs, func(i, j int) bool {
			if rs[i].rang != rs[j].rang {
				return rs[i].rang < rs[j].rang
			}
			return rs[i].nom < rs[j].nom
		})
	}
	out := make([]store.TituloLista, len(rs))
	for i, r := range rs {
		out[i] = r.t
	}
	return out
}

// redirigirBusqueda sends /?q=… and /?genero=… (old links) to /buscar with the same parameters.
func redirigirBusqueda(w http.ResponseWriter, r *http.Request) bool {
	v := url.Values{}
	for _, k := range []string{"q", "genero"} {
		if x := r.URL.Query().Get(k); x != "" {
			v.Set(k, x)
		}
	}
	if len(v) == 0 {
		return false
	}
	http.Redirect(w, r, "/buscar?"+v.Encode(), http.StatusFound)
	return true
}

// registrarBuscar adds /buscar: the full page, or just a fragment with parcial=1 (results) or sugerir=1 (bar panel).
func registrarBuscar(mux *http.ServeMux, st *store.Store) {
	mux.HandleFunc("GET /buscar", func(w http.ResponseWriter, r *http.Request) {
		qs := r.URL.Query()
		q, genero := recortar(qs.Get("q"), consultaMax), recortar(qs.Get("genero"), consultaMax)
		todos, err := st.TitulosLista()
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		if qs.Get("sugerir") == "1" {
			ts := buscarTitulos(todos, q, "")
			v := ui.SugerenciasVista{Q: q, Total: len(ts), Titulos: ts[:min(len(ts), sugerenciaMax)]}
			w.Header().Set("Cache-Control", "no-store")
			pintar(w, r, http.StatusOK, ui.Sugerencias(v))
			return
		}
		v := ui.BuscarVista{Q: q, Genero: genero, Vacia: len(todos) == 0}
		generos := map[string]bool{}
		for _, t := range todos {
			for _, g := range ui.ListaGeneros(t.Generos) {
				generos[g] = true
			}
		}
		v.Generos = slices.Sorted(maps.Keys(generos))
		v.Titulos = buscarTitulos(todos, q, genero)
		if v.Explorando() { // no filter: newest first (alphabetical on equal date)
			sort.SliceStable(v.Titulos, func(i, j int) bool { return v.Titulos[i].Alta > v.Titulos[j].Alta })
		}
		if qs.Get("parcial") == "1" {
			w.Header().Set("Cache-Control", "no-store")
			pintar(w, r, http.StatusOK, ui.ResultadosBuscar(v))
			return
		}
		pintar(w, r, http.StatusOK, ui.Buscar(assets.URLCSS, v))
	})
}
