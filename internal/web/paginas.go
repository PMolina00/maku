package web

import (
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"maps"
	"mime"
	"net/http"
	"slices"
	"sort"
	"strconv"

	"github.com/a-h/templ"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// registrarPaginas adds the library, the title page and the static files.
func init() {
	// Go does not know .woff2 out of the box and without a type the browser may reject the font.
	_ = mime.AddExtensionType(".woff2", "font/woff2")
}

func registrarPaginas(mux *http.ServeMux, st *store.Store) {
	estaticos, _ := fs.Sub(assets.FS, "static")
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", cacheLarga(http.FileServerFS(estaticos))))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if redirigirBusqueda(w, r) {
			return
		}
		perfil, _ := perfilDe(r)
		p, err := portadaDe(st, perfil)
		if err != nil {
			errorPagina(w, r, err)
			return
		}
		pintar(w, r, http.StatusOK, ui.Biblioteca(assets.URLCSS, p))
	})
	registrarBuscar(mux, st)
	registrarReproductor(mux, st)
	mux.HandleFunc("GET /title/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
		t, err := st.ObtenerTitle(id)
		if errors.Is(err, sql.ErrNoRows) {
			pintar(w, r, http.StatusNotFound, ui.Error(assets.URLCSS, http.StatusNotFound, i18n.T(r.Context(), "browse.err.no_title_page")))
			return
		}
		if err == nil {
			var f ui.FichaVista
			perfil, _ := perfilDe(r)
			if f, err = fichaDe(st, perfil, t); err == nil {
				pintar(w, r, http.StatusOK, ui.Ficha(assets.URLCSS, f))
				return
			}
		}
		errorPagina(w, r, err)
	})
}

// recientesMax is the size of the "Recently added" row.
const recientesMax = 12

// portadaDe gathers the rows and sections of the home page.
func portadaDe(st *store.Store, perfil int64) (ui.PortadaVista, error) {
	var p ui.PortadaVista
	todos, err := st.TitulosLista()
	if err != nil {
		return p, err
	}
	p.Vacia = len(todos) == 0
	imagen := map[int64]bool{}
	generos := map[string]bool{}
	for _, t := range todos {
		imagen[t.ID] = t.Poster
		for _, g := range ui.ListaGeneros(t.Generos) {
			generos[g] = true
		}
		switch {
		case t.SinClasificar:
			p.SinClasificar = append(p.SinClasificar, t)
		case t.Kind == "show":
			p.Series = append(p.Series, t)
		default:
			p.Peliculas = append(p.Peliculas, t)
		}
		if !t.SinClasificar && t.Alta > 0 {
			p.Recientes = append(p.Recientes, t)
		}
	}
	p.Generos = slices.Sorted(maps.Keys(generos))
	// Newest first (mtime of their files); those without a date stay out of the row.
	sort.SliceStable(p.Recientes, func(i, j int) bool { return p.Recientes[i].Alta > p.Recientes[j].Alta })
	if len(p.Recientes) > recientesMax {
		p.Recientes = p.Recientes[:recientesMax]
	}
	var ids []int64
	if perfil != 0 {
		if ids, err = st.IDsLista(perfil); err != nil {
			return p, err
		}
	}
	por := map[int64]store.TituloLista{}
	for _, t := range todos {
		por[t.ID] = t
	}
	for _, id := range ids {
		if t, ok := por[id]; ok {
			p.MiLista = append(p.MiLista, t)
		}
	}
	var cont []store.Continuar
	if perfil != 0 {
		if cont, err = st.ContinuarViendo(perfil, 12); err != nil {
			return p, err
		}
	}
	for _, c := range cont {
		p.Continuar = append(p.Continuar, ui.ContinuarVista{Continuar: c, Imagen: imagen[c.TitleID]})
	}
	// Hero: the first of "Continue watching"; if none, the most recent (or the first in the list).
	if len(todos) > 0 {
		porID := map[int64]store.TituloLista{}
		for _, t := range todos {
			porID[t.ID] = t
		}
		var t store.TituloLista
		var ok bool
		if len(cont) > 0 {
			t, ok = porID[cont[0].TitleID]
		}
		if ok {
			p.Destacado = &ui.DestacadoVista{TituloLista: t, Continuar: true, FileID: cont[0].FileID}
		} else if len(p.Recientes) > 0 {
			p.Destacado = &ui.DestacadoVista{TituloLista: p.Recientes[0]}
		} else {
			p.Destacado = &ui.DestacadoVista{TituloLista: todos[0]}
		}
	}
	return p, nil
}

// principalDe picks the file for the main button: the most recently started; otherwise the first
// unwatched; if everything is watched, the first.
func principalDe(st *store.Store, perfil, titleID int64, f ui.FichaVista) (ui.PrincipalVista, error) {
	var todos []ui.ArchivoVista
	todos = append(todos, f.Archivos...)
	for _, t := range f.Temporadas {
		for _, e := range t.Episodios {
			todos = append(todos, e.Archivos...)
		}
	}
	if len(todos) == 0 {
		return ui.PrincipalVista{}, nil
	}
	cont, err := st.ContinuarViendo(perfil, 500)
	if err != nil {
		return ui.PrincipalVista{}, err
	}
	for _, c := range cont {
		if c.TitleID == titleID {
			return ui.PrincipalVista{FileID: c.FileID, Pos: c.Posicion}, nil
		}
	}
	for _, a := range todos {
		if !a.Visto {
			return ui.PrincipalVista{FileID: a.File.ID}, nil
		}
	}
	return ui.PrincipalVista{FileID: todos[0].File.ID}, nil
}

// fichaDe gathers metadata, files, tracks and, for series, seasons and episodes.
func fichaDe(st *store.Store, perfil int64, t store.Title) (f ui.FichaVista, err error) {
	if f, err = fichaArchivos(st, perfil, t); err != nil {
		return f, err
	}
	if f.Meta, err = st.LeerMeta(t.ID); err != nil {
		return f, err
	}
	f.Nombre = t.Name
	if f.Meta.Estado == store.MetaIdentificado {
		if f.Meta.Titulo != "" {
			f.Nombre = f.Meta.Titulo
		}
		if f.Meta.Anio > 0 {
			f.Title.Year = f.Meta.Anio
		}
		if t.Kind == "show" {
			if eps, err := st.EpisodiosMeta(t.ID); err == nil {
				for i, tv := range f.Temporadas {
					for j, ev := range tv.Episodios {
						m := eps[store.ClaveEp{Temporada: tv.Numero, Numero: ev.Numero}]
						e := &f.Temporadas[i].Episodios[j]
						e.Titulo, e.Descripcion, e.Miniatura = m.Titulo, m.Descripcion, m.Miniatura
					}
				}
			}
		}
	} else {
		f.Meta = store.Meta{} // unidentified titles show no metadata or images
	}
	if perfil != 0 {
		if f.EnLista, err = st.EnLista(perfil, t.ID); err != nil {
			return f, err
		}
	}
	f.Principal, err = principalDe(st, perfil, t.ID, f)
	return f, err
}

// fichaArchivos gathers files, tracks and, for series, seasons and episodes.
func fichaArchivos(st *store.Store, perfil int64, t store.Title) (ui.FichaVista, error) {
	f := ui.FichaVista{Title: t}
	progs, err := st.ProgresosDeTitle(perfil, t.ID)
	if err != nil {
		return f, err
	}
	vista := func(fs []store.File) ([]ui.ArchivoVista, error) {
		var out []ui.ArchivoVista
		for _, x := range fs {
			ss, err := st.StreamsDeFile(x.ID)
			if err != nil {
				return nil, err
			}
			p := progs[x.ID]
			out = append(out, ui.ArchivoVista{File: x, Streams: ss, Pos: p.Posicion, Visto: p.Visto})
		}
		return out, nil
	}

	if t.Kind != "show" {
		fs, err := st.FilesDeTitle(t.ID)
		if err != nil {
			return f, err
		}
		f.Archivos, err = vista(fs)
		return f, err
	}
	ts, err := st.TemporadasDeTitle(t.ID)
	for _, s := range ts {
		tv := ui.TemporadaVista{Numero: s.Number}
		for _, e := range s.Episodios {
			ev := ui.EpisodioVista{Numero: e.Number, Nombre: e.Name}
			if ev.Archivos, err = vista(e.Files); err != nil {
				return f, err
			}
			tv.Episodios = append(tv.Episodios, ev)
		}
		f.Temporadas = append(f.Temporadas, tv)
	}
	return f, err
}

func pintar(w http.ResponseWriter, r *http.Request, estado int, c templ.Component) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(estado)
	_ = c.Render(r.Context(), w)
}

// errorPagina logs the error and responds 500 without details.
func errorPagina(w http.ResponseWriter, r *http.Request, err error) {
	slog.Error("internal error", "metodo", r.Method, "ruta", r.URL.Path, "error", err)
	http.Error(w, i18n.T(r.Context(), "browse.http.internal"), http.StatusInternalServerError)
}

// cacheLarga marks static files as cacheable (the URL carries a content hash).
func cacheLarga(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		h.ServeHTTP(w, r)
	})
}
