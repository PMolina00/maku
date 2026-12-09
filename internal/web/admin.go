package web

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/web/assets"
	"github.com/PMolina00/maku/internal/web/ui"
)

// AdminDeps is the read-only data behind the /admin page; none of it includes secrets.
type AdminDeps struct {
	EstadoEscaneo func() scan.Estado // nil = scan section unavailable
	Version       string             // vacío = se omite
	FFmpeg        string
	Escuchar      []string
	DirCache      string
	DirDatos      string
	TopeSegmentos int64 // bytes; 0 = no limit
	OptimTope     int64
	OptimAuto     bool
	TMDBActivo    bool
	cache         adminCache
}

// adminCache avoids walking directories and spawning ffmpeg on every refresh.
type adminCache struct {
	mu      sync.Mutex
	hasta   time.Time
	tamanos map[string]int64
	ffmpeg  string
}

var inicioProceso = time.Now()

// tamanoDir sums the size of the files in a directory (0 if it does not exist).
func tamanoDir(dir string) int64 {
	var n int64
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			if i, err := e.Info(); err == nil {
				n += i.Size()
			}
		}
		return nil
	})
	return n
}

// tamanos returns the size of each cache, recomputed at most every 30 s.
func (a *AdminDeps) tamanos() map[string]int64 {
	c := &a.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.tamanos != nil && time.Now().Before(c.hasta) {
		return c.tamanos
	}
	t := map[string]int64{
		"seg":   tamanoDir(filepath.Join(a.DirCache, "seg")),
		"subs":  tamanoDir(filepath.Join(a.DirCache, "subs")),
		"optim": tamanoDir(filepath.Join(a.DirCache, "optim")),
		"img":   tamanoDir(filepath.Join(a.DirDatos, "img")),
	}
	bd, _ := filepath.Glob(filepath.Join(a.DirDatos, "maku.db*"))
	for _, f := range bd {
		if i, err := os.Stat(f); err == nil {
			t["db"] += i.Size()
		}
	}
	// Subtitles already extracted: directories with listo.json.
	listos, _ := filepath.Glob(filepath.Join(a.DirCache, "subs", "*", "listo.json"))
	t["subs_listos"] = int64(len(listos))
	c.tamanos, c.hasta = t, time.Now().Add(30*time.Second)
	return t
}

// versionFFmpeg returns the first line of `ffmpeg -version` (cached).
func (a *AdminDeps) versionFFmpeg() string {
	c := &a.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ffmpeg == "" && a.FFmpeg != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, a.FFmpeg, "-version").Output()
		c.ffmpeg = "unknown"
		if err == nil {
			c.ffmpeg, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
		}
	}
	if c.ffmpeg == "" {
		return "Not available"
	}
	return c.ffmpeg
}

// bytesTexto formats bytes as KB, MB or GB.
func bytesTexto(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
}

// duracionTexto formats a duration such as "2 h 05 min", "3 min 04 s" or "12 s".
func duracionTexto(d time.Duration) string {
	s := int(d.Seconds())
	switch {
	case s >= 3600:
		return fmt.Sprintf("%d h %02d min", s/3600, s%3600/60)
	case s >= 60:
		return fmt.Sprintf("%d min %02d s", s/60, s%60)
	}
	return fmt.Sprintf("%d s", s)
}

func horaTexto(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("2006-01-02 15:04:05")
}

func fila(etiqueta, valor string) ui.Fila { return ui.Fila{Etiqueta: etiqueta, Valor: valor} }

func anioTexto(y int) string {
	if y <= 0 {
		return ""
	}
	return fmt.Sprintf("(%d)", y)
}

func topeTexto(n int64) string {
	if n <= 0 {
		return "no limit"
	}
	return bytesTexto(n)
}

var fasesTexto = map[string]string{
	scan.FaseInactivo:    "Idle",
	scan.FaseRecorriendo: "Walking folders",
	scan.FasePreparando:  "Preparing files",
	scan.FaseSubtitulos:  "Extracting subtitles",
}

func escaneoVista(e scan.Estado, puede bool) *ui.EscaneoVista {
	txt := fasesTexto[e.Fase]
	if txt == "" {
		txt = e.Fase
	}
	dur := "—"
	if !e.Inicio.IsZero() {
		fin := e.Fin
		if fin.IsZero() {
			fin = time.Now()
		}
		dur = duracionTexto(fin.Sub(e.Inicio))
	}
	k := func(clave, etiqueta, valor string) ui.Fila {
		return ui.Fila{Etiqueta: etiqueta, Valor: valor, Clave: clave}
	}
	n := func(v int) string { return fmt.Sprint(v) }
	r := e.Resumen
	lamp, lampTxt := "idle", "Idle"
	switch {
	case e.Fase == scan.FaseRecorriendo:
		lamp, lampTxt = "live", "Scanning"
	case e.Fase == scan.FasePreparando || e.Fase == scan.FaseSubtitulos:
		lamp, lampTxt = "live", "Preparing"
	case e.Errores > 0:
		lamp, lampTxt = "caution", "With errors"
	}
	v := &ui.EscaneoVista{Fase: e.Fase, FaseTexto: txt, Archivo: e.ArchivoActual, Lampara: lamp, LamparaTexto: lampTxt, Hechos: e.Hechos, Total: e.Total, PuedeEscanear: puede,
		Filas: []ui.Fila{
			k("inicio", "Cycle start", horaTexto(e.Inicio)), k("fin", "Cycle end", horaTexto(e.Fin)), k("duracion", "Duration", dur),
			k("progreso", "Progress", fmt.Sprintf("%d / %d", e.Hechos, e.Total)),
			k("nuevos", "New", n(r.Nuevos)), k("actualizados", "Modified", n(r.Actualizados)), k("sin_cambios", "Unchanged", n(r.SinCambios)),
			k("borrados", "Deleted", n(r.Borrados)), k("sin_clasificar", "Unclassified", n(r.SinClasificar)),
			k("errores_recorrido", "Walk errors", n(r.Errores)), k("errores_ciclo", "Cycle errors", n(e.Errores)),
		}}
	for _, x := range e.UltimosErrores {
		v.Errores = append(v.Errores, ui.ErrorVista{Archivo: x.Archivo, Error: x.Error})
	}
	return v
}

// jsonEscaneo flattens the scan section for admin.js: each row Clave is a property.
func jsonEscaneo(v *ui.EscaneoVista) map[string]any {
	m := map[string]any{"lampara": v.Lampara, "lampara_texto": v.LamparaTexto, "fase": v.Fase, "fase_texto": v.FaseTexto, "archivo": v.Archivo, "hechos": v.Hechos, "total": v.Total}
	for _, f := range v.Filas {
		m[f.Clave] = f.Valor
	}
	return m
}

// secciones computes the other sections; those that cannot be computed keep nil Filas.
func (d Deps) secciones(a *AdminDeps) []ui.SeccionVista {
	sino := func(b bool) string {
		if b {
			return "Enabled"
		}
		return "Disabled"
	}
	var bib, met, opt, alm, sis ui.SeccionVista
	bib.Titulo, met.Titulo, opt.Titulo, alm.Titulo, sis.Titulo = "Library", "Metadata", "Compatible versions", "Storage", "System"
	tam := a.tamanos()

	if d.Store != nil {
		if r, err := d.Store.ResumenBiblioteca(); err == nil {
			bib.Filas = []ui.Fila{
				fila("Movies", fmt.Sprint(r.Peliculas)), fila("Series", fmt.Sprint(r.Series)), fila("Unclassified", fmt.Sprint(r.SinClasificar)),
				fila("Seasons", fmt.Sprint(r.Temporadas)), fila("Episodes", fmt.Sprint(r.Episodios)), fila("Files", fmt.Sprint(r.Archivos)),
				fila("Prepared", fmt.Sprintf("%d of %d (%d pending)", r.Preparados, r.Archivos, r.Archivos-r.Preparados)),
				fila("Subtitles extracted", fmt.Sprintf("%d of %d files with subtitles", min(tam["subs_listos"], r.ConSubs), r.ConSubs)),
				fila("Total duration", duracionTexto(time.Duration(r.Duracion*float64(time.Second)))), fila("Total size", bytesTexto(r.Bytes)),
			}
		}
		if r, err := d.Store.ResumenMeta(); err == nil {
			met.Filas = []ui.Fila{
				fila("TMDB", sino(a.TMDBActivo)), fila("Identified", fmt.Sprintf("%d (%d with downloaded images)", r.Identificados, r.ConImagenes)),
				fila("Not found", fmt.Sprint(len(r.NoEncontrados))), fila("Pending", fmt.Sprint(r.Pendientes)),
				fila("Series with complete episodes", fmt.Sprintf("%d of %d", r.SeriesCompletas, r.SeriesTotal)),
			}
			met.Aviso = "Titles not found"
			for _, t := range r.NoEncontrados {
				met.Lista = append(met.Lista, ui.ItemLista{Texto: strings.TrimSpace(t.Name + " " + anioTexto(t.Year)), Href: fmt.Sprintf("/title/%d/identificar", t.ID)})
			}
		}
	}

	opt.Filas = []ui.Fila{fila("Automatic mode", sino(a.OptimAuto)), fila("Artifacts", bytesTexto(tam["optim"])+" on disk"), fila("Limit", topeTexto(a.OptimTope))}
	if c, ok := d.Optim.(interface {
		Resumen() (*optim.EnCurso, int)
	}); ok {
		cur, esperan := c.Resumen()
		trabajo := "None"
		if cur != nil {
			trabajo = fmt.Sprintf("File %d (%.0f%%)", cur.FileID, cur.Porcentaje)
		}
		opt.Filas = append(opt.Filas, fila("In progress", trabajo), fila("Queued", fmt.Sprint(esperan)))
	}

	libre := "unknown"
	if n, ok := espacioLibre(a.DirCache); ok {
		libre = bytesTexto(n)
	}
	alm.Filas = []ui.Fila{
		fila("Segments", fmt.Sprintf("%s (limit %s)", bytesTexto(tam["seg"]), topeTexto(a.TopeSegmentos))),
		fila("Subtitles and fonts", bytesTexto(tam["subs"])),
		fila("Compatible versions", fmt.Sprintf("%s (limit %s)", bytesTexto(tam["optim"]), topeTexto(a.OptimTope))),
		fila("Images", bytesTexto(tam["img"])), fila("Database", bytesTexto(tam["db"])), fila("Free space on the cache disk", libre),
	}

	for _, r := range d.Raices {
		estado := "accessible"
		if i, err := os.Stat(r); err != nil || !i.IsDir() {
			estado = "not accessible"
		}
		sis.Filas = append(sis.Filas, fila("Root", r+" ("+estado+")"))
	}
	if a.Version != "" {
		sis.Filas = append(sis.Filas, fila("maku version", a.Version))
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	sis.Filas = append(sis.Filas, fila("ffmpeg", a.versionFFmpeg()), fila("Listening on", strings.Join(a.Escuchar, ", ")),
		fila("Uptime", duracionTexto(time.Since(inicioProceso))), fila("Process memory", fmt.Sprintf("%.0f MB", float64(ms.Sys)/(1<<20))))
	if d.Sesiones != nil {
		sis.Filas = append(sis.Filas, fila("Active playback sessions", fmt.Sprint(d.Sesiones.Activas())))
	}
	return []ui.SeccionVista{bib, met, opt, alm, sis}
}

// escaneoDe returns the scan section, or nil if there is no service.
func (d Deps) escaneoDe() *ui.EscaneoVista {
	if d.Admin == nil || d.Admin.EstadoEscaneo == nil {
		return nil
	}
	return escaneoVista(d.Admin.EstadoEscaneo(), d.PedirEscaneo != nil)
}

// registrarAdmin adds GET /admin, POST /admin/escanear and GET /api/admin/estado (session required).
func registrarAdmin(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		v := ui.AdminVista{Escaneo: d.escaneoDe(), JS: assets.URLAdmin, Sesiones: d.sesionesVista()}
		v.Medidores = d.medidores(v.Escaneo)
		if d.Admin != nil {
			v.Secciones = d.secciones(d.Admin)
		} else {
			for _, t := range []string{"Library", "Metadata", "Compatible versions", "Storage", "System"} {
				v.Secciones = append(v.Secciones, ui.SeccionVista{Titulo: t})
			}
		}
		pintar(w, r, http.StatusOK, ui.Admin(assets.URLCSS, v))
	}))
	mux.HandleFunc("POST /admin/escanear", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		if d.PedirEscaneo == nil {
			http.Error(w, "scanner not available", http.StatusServiceUnavailable)
			return
		}
		d.PedirEscaneo()
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /api/admin/estado", exigirPermiso("administrar", func(w http.ResponseWriter, _ *http.Request) {
		esc := d.escaneoDe()
		if esc == nil {
			http.Error(w, "scanner not available", http.StatusServiceUnavailable)
			return
		}
		m := jsonEscaneo(esc)
		meds := map[string]any{}
		for _, x := range d.medidores(esc) {
			meds[x.Clave] = map[string]any{"lectura": x.Lectura, "pct": x.Pct, "precaucion": x.Precaucion}
		}
		m["medidores"] = meds
		m["sesiones"] = d.sesionesVista()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(m)
	}))
}

// viasTexto holds the labels for the route of each HLS session.
var viasTexto = map[string]string{
	"remux":   "REMUX",
	"audio":   "TRANSCODED AUDIO",
	"version": "COMPATIBLE VERSION",
}

// sesionesVista summarizes the active HLS sessions. Direct playback through Range (/file)
// does not go through the session manager, so it is not listed here.
func (d Deps) sesionesVista() []ui.SesionVista {
	out := []ui.SesionVista{}
	if d.Sesiones == nil {
		return out
	}
	for _, r := range d.Sesiones.Resumenes() {
		via := viasTexto[r.Via]
		if via == "" {
			via = strings.ToUpper(r.Via)
		}
		out = append(out, ui.SesionVista{Archivo: r.Archivo, Via: via, Desde: "for " + duracionTexto(time.Since(r.Desde))})
	}
	return out
}

// medidor builds a gauge card when there is a limit; above 80 % it switches to caution.
func medidor(clave, etiqueta string, usado, tope int64, lectura string) ui.MedidorVista {
	m := ui.MedidorVista{Clave: clave, Etiqueta: etiqueta, Lectura: lectura, Pct: -1}
	if tope > 0 {
		m.Pct = int(min(usado*100/tope, 100))
		m.Precaucion = m.Pct >= 80
	}
	return m
}

// medidores computes the panel's gauge row from data maku already has.
func (d Deps) medidores(esc *ui.EscaneoVista) []ui.MedidorVista {
	rep := 0
	if d.Sesiones != nil {
		rep = d.Sesiones.Activas()
	}
	ms := []ui.MedidorVista{{Clave: "reproducciones", Etiqueta: "Active playbacks", Lectura: fmt.Sprint(rep), Pct: -1}}
	prog := ui.MedidorVista{Clave: "progreso", Etiqueta: "Scan and preparation", Lectura: "—", Pct: -1}
	if esc != nil && esc.Total > 0 {
		prog.Lectura = fmt.Sprintf("%d/%d", esc.Hechos, esc.Total)
		prog.Pct = min(esc.Hechos*100/esc.Total, 100)
	}
	ms = append(ms, prog)
	if a := d.Admin; a != nil {
		tam := a.tamanos()
		ms = append(ms,
			medidor("cache", "Segment cache", tam["seg"], a.TopeSegmentos, bytesTexto(tam["seg"])+" / "+topeTexto(a.TopeSegmentos)),
			medidor("versiones", "Compatible versions", tam["optim"], a.OptimTope, bytesTexto(tam["optim"])+" / "+topeTexto(a.OptimTope)))
		libre := "?"
		if n, ok := espacioLibre(a.DirCache); ok {
			libre = bytesTexto(n)
		}
		ms = append(ms, ui.MedidorVista{Clave: "libre", Etiqueta: "Free space", Lectura: libre, Pct: -1})
	}
	return append(ms, medidoresSistema()...)
}
