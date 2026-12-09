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

	"github.com/PMolina00/maku/internal/i18n"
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
	// ffmpegFalla is set when `ffmpeg -version` failed; the text is translated on each use.
	ffmpegFalla bool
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
func (a *AdminDeps) versionFFmpeg(ctx context.Context) string {
	c := &a.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ffmpeg == "" && a.FFmpeg != "" {
		cctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(cctx, a.FFmpeg, "-version").Output()
		c.ffmpegFalla = true
		if err == nil {
			c.ffmpegFalla = false
			c.ffmpeg, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
		}
	}
	if c.ffmpegFalla {
		return i18n.T(ctx, "admin.common.unknown_version")
	}
	if c.ffmpeg == "" {
		return i18n.T(ctx, "admin.common.not_available")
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

func horaTexto(ctx context.Context, t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return i18n.FechaHora(ctx, t.Local())
}

func fila(etiqueta, valor string) ui.Fila { return ui.Fila{Etiqueta: etiqueta, Valor: valor} }

func anioTexto(y int) string {
	if y <= 0 {
		return ""
	}
	return fmt.Sprintf("(%d)", y)
}

func topeTexto(ctx context.Context, n int64) string {
	if n <= 0 {
		return i18n.T(ctx, "admin.common.no_limit")
	}
	return bytesTexto(n)
}

var fasesClave = map[string]string{
	scan.FaseInactivo:    "admin.scan.phase.inactivo",
	scan.FaseRecorriendo: "admin.scan.phase.recorriendo",
	scan.FasePreparando:  "admin.scan.phase.preparando",
	scan.FaseSubtitulos:  "admin.scan.phase.subtitulos",
}

func escaneoVista(ctx context.Context, e scan.Estado, puede bool) *ui.EscaneoVista {
	txt := e.Fase
	if k := fasesClave[e.Fase]; k != "" {
		txt = i18n.T(ctx, k)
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
	lamp, lampTxt := "idle", i18n.T(ctx, "admin.scan.lamp.idle")
	switch {
	case e.Fase == scan.FaseRecorriendo:
		lamp, lampTxt = "live", i18n.T(ctx, "admin.scan.lamp.scanning")
	case e.Fase == scan.FasePreparando || e.Fase == scan.FaseSubtitulos:
		lamp, lampTxt = "live", i18n.T(ctx, "admin.scan.lamp.preparing")
	case e.Errores > 0:
		lamp, lampTxt = "caution", i18n.T(ctx, "admin.scan.lamp.errors")
	}
	v := &ui.EscaneoVista{Fase: e.Fase, FaseTexto: txt, Archivo: e.ArchivoActual, Lampara: lamp, LamparaTexto: lampTxt, Hechos: e.Hechos, Total: e.Total, PuedeEscanear: puede,
		Filas: []ui.Fila{
			k("inicio", i18n.T(ctx, "admin.scan.row.start"), horaTexto(ctx, e.Inicio)), k("fin", i18n.T(ctx, "admin.scan.row.end"), horaTexto(ctx, e.Fin)), k("duracion", i18n.T(ctx, "admin.scan.row.duration"), dur),
			k("progreso", i18n.T(ctx, "admin.scan.row.progress"), fmt.Sprintf("%d / %d", e.Hechos, e.Total)),
			k("nuevos", i18n.T(ctx, "admin.scan.row.new"), n(r.Nuevos)), k("actualizados", i18n.T(ctx, "admin.scan.row.modified"), n(r.Actualizados)), k("sin_cambios", i18n.T(ctx, "admin.scan.row.unchanged"), n(r.SinCambios)),
			k("borrados", i18n.T(ctx, "admin.scan.row.deleted"), n(r.Borrados)), k("sin_clasificar", i18n.T(ctx, "admin.scan.row.unclassified"), n(r.SinClasificar)),
			k("errores_recorrido", i18n.T(ctx, "admin.scan.row.walk_errors"), n(r.Errores)), k("errores_ciclo", i18n.T(ctx, "admin.scan.row.cycle_errors"), n(e.Errores)),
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
func (d Deps) secciones(ctx context.Context, a *AdminDeps) []ui.SeccionVista {
	sino := func(b bool) string {
		if b {
			return i18n.T(ctx, "admin.common.enabled")
		}
		return i18n.T(ctx, "admin.common.disabled")
	}
	var bib, met, opt, alm, sis ui.SeccionVista
	bib.Titulo, met.Titulo, opt.Titulo, alm.Titulo, sis.Titulo = tituloSeccion(ctx, 0), tituloSeccion(ctx, 1), tituloSeccion(ctx, 2), tituloSeccion(ctx, 3), tituloSeccion(ctx, 4)
	tam := a.tamanos()

	if d.Store != nil {
		if r, err := d.Store.ResumenBiblioteca(); err == nil {
			bib.Filas = []ui.Fila{
				fila(i18n.T(ctx, "admin.lib.movies"), fmt.Sprint(r.Peliculas)), fila(i18n.T(ctx, "admin.lib.series"), fmt.Sprint(r.Series)), fila(i18n.T(ctx, "admin.lib.unclassified"), fmt.Sprint(r.SinClasificar)),
				fila(i18n.T(ctx, "admin.lib.seasons"), fmt.Sprint(r.Temporadas)), fila(i18n.T(ctx, "admin.lib.episodes"), fmt.Sprint(r.Episodios)), fila(i18n.T(ctx, "admin.lib.files"), fmt.Sprint(r.Archivos)),
				fila(i18n.T(ctx, "admin.lib.prepared"), i18n.T(ctx, "admin.lib.prepared_value", r.Preparados, r.Archivos, r.Archivos-r.Preparados)),
				fila(i18n.T(ctx, "admin.lib.subs_extracted"), i18n.T(ctx, "admin.lib.subs_value", min(tam["subs_listos"], r.ConSubs), r.ConSubs)),
				fila(i18n.T(ctx, "admin.lib.total_duration"), duracionTexto(time.Duration(r.Duracion*float64(time.Second)))), fila(i18n.T(ctx, "admin.lib.total_size"), bytesTexto(r.Bytes)),
			}
		}
		if r, err := d.Store.ResumenMeta(); err == nil {
			met.Filas = []ui.Fila{
				fila("TMDB", sino(a.TMDBActivo)), fila(i18n.T(ctx, "admin.meta.identified"), i18n.T(ctx, "admin.meta.identified_value", r.Identificados, r.ConImagenes)),
				fila(i18n.T(ctx, "admin.meta.not_found"), fmt.Sprint(len(r.NoEncontrados))), fila(i18n.T(ctx, "admin.meta.pending"), fmt.Sprint(r.Pendientes)),
				fila(i18n.T(ctx, "admin.meta.complete_series"), i18n.T(ctx, "admin.meta.complete_series_value", r.SeriesCompletas, r.SeriesTotal)),
			}
			met.Aviso = i18n.T(ctx, "admin.meta.titles_not_found")
			for _, t := range r.NoEncontrados {
				met.Lista = append(met.Lista, ui.ItemLista{Texto: strings.TrimSpace(t.Name + " " + anioTexto(t.Year)), Href: fmt.Sprintf("/title/%d/identificar", t.ID)})
			}
		}
	}

	opt.Filas = []ui.Fila{fila(i18n.T(ctx, "admin.opt.auto"), sino(a.OptimAuto)), fila(i18n.T(ctx, "admin.opt.artifacts"), i18n.T(ctx, "admin.opt.on_disk", bytesTexto(tam["optim"]))), fila(i18n.T(ctx, "admin.opt.limit"), topeTexto(ctx, a.OptimTope))}
	if c, ok := d.Optim.(interface {
		Resumen() (*optim.EnCurso, int)
	}); ok {
		cur, esperan := c.Resumen()
		trabajo := i18n.T(ctx, "admin.common.none")
		if cur != nil {
			trabajo = i18n.T(ctx, "admin.opt.job", cur.FileID, cur.Porcentaje)
		}
		opt.Filas = append(opt.Filas, fila(i18n.T(ctx, "admin.opt.in_progress"), trabajo), fila(i18n.T(ctx, "admin.opt.queued"), fmt.Sprint(esperan)))
	}

	libre := i18n.T(ctx, "admin.common.unknown")
	if n, ok := espacioLibre(a.DirCache); ok {
		libre = bytesTexto(n)
	}
	alm.Filas = []ui.Fila{
		fila(i18n.T(ctx, "admin.sto.segments"), i18n.T(ctx, "admin.sto.with_limit", bytesTexto(tam["seg"]), topeTexto(ctx, a.TopeSegmentos))),
		fila(i18n.T(ctx, "admin.sto.subs_fonts"), bytesTexto(tam["subs"])),
		fila(i18n.T(ctx, "admin.sec.compatible"), i18n.T(ctx, "admin.sto.with_limit", bytesTexto(tam["optim"]), topeTexto(ctx, a.OptimTope))),
		fila(i18n.T(ctx, "admin.sto.images"), bytesTexto(tam["img"])), fila(i18n.T(ctx, "admin.sto.database"), bytesTexto(tam["db"])), fila(i18n.T(ctx, "admin.sto.free_cache"), libre),
	}

	for _, r := range d.Raices {
		estado := i18n.T(ctx, "admin.sys.accessible")
		if i, err := os.Stat(r); err != nil || !i.IsDir() {
			estado = i18n.T(ctx, "admin.sys.not_accessible")
		}
		sis.Filas = append(sis.Filas, fila(i18n.T(ctx, "admin.sys.root"), r+" ("+estado+")"))
	}
	if a.Version != "" {
		sis.Filas = append(sis.Filas, fila(i18n.T(ctx, "admin.sys.version"), a.Version))
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	sis.Filas = append(sis.Filas, fila("ffmpeg", a.versionFFmpeg(ctx)), fila(i18n.T(ctx, "admin.sys.listening"), strings.Join(a.Escuchar, ", ")),
		fila(i18n.T(ctx, "admin.sys.uptime"), duracionTexto(time.Since(inicioProceso))), fila(i18n.T(ctx, "admin.sys.memory"), fmt.Sprintf("%.0f MB", float64(ms.Sys)/(1<<20))))
	if d.Sesiones != nil {
		sis.Filas = append(sis.Filas, fila(i18n.T(ctx, "admin.sys.sessions"), fmt.Sprint(d.Sesiones.Activas())))
	}
	return []ui.SeccionVista{bib, met, opt, alm, sis}
}

// escaneoDe returns the scan section, or nil if there is no service.
func (d Deps) escaneoDe(ctx context.Context) *ui.EscaneoVista {
	if d.Admin == nil || d.Admin.EstadoEscaneo == nil {
		return nil
	}
	return escaneoVista(ctx, d.Admin.EstadoEscaneo(), d.PedirEscaneo != nil)
}

// registrarAdmin adds GET /admin, POST /admin/escanear and GET /api/admin/estado (session required).
func registrarAdmin(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		v := ui.AdminVista{Escaneo: d.escaneoDe(r.Context()), JS: assets.URLAdmin, Sesiones: d.sesionesVista(r.Context())}
		v.Medidores = d.medidores(r.Context(), v.Escaneo)
		if d.Admin != nil {
			v.Secciones = d.secciones(r.Context(), d.Admin)
		} else {
			for i := range seccionesClave {
				v.Secciones = append(v.Secciones, ui.SeccionVista{Titulo: tituloSeccion(r.Context(), i)})
			}
		}
		pintar(w, r, http.StatusOK, ui.Admin(assets.URLCSS, v))
	}))
	mux.HandleFunc("POST /admin/escanear", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		if d.PedirEscaneo == nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.scanner"), http.StatusServiceUnavailable)
			return
		}
		d.PedirEscaneo()
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /api/admin/estado", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		esc := d.escaneoDe(r.Context())
		if esc == nil {
			http.Error(w, i18n.T(r.Context(), "admin.http.scanner"), http.StatusServiceUnavailable)
			return
		}
		m := jsonEscaneo(esc)
		meds := map[string]any{}
		for _, x := range d.medidores(r.Context(), esc) {
			meds[x.Clave] = map[string]any{"lectura": x.Lectura, "pct": x.Pct, "precaucion": x.Precaucion}
		}
		m["medidores"] = meds
		m["sesiones"] = d.sesionesVista(r.Context())
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(m)
	}))
}

// viasTexto holds the labels for the route of each HLS session.
var viasClave = map[string]string{
	"remux":   "admin.via.remux",
	"audio":   "admin.via.audio",
	"version": "admin.via.version",
}

// seccionesClave are the dashboard sections, in display order.
var seccionesClave = []string{"admin.sec.library", "admin.sec.metadata", "admin.sec.compatible", "admin.sec.storage", "admin.sec.system"}

func tituloSeccion(ctx context.Context, i int) string { return i18n.T(ctx, seccionesClave[i]) }

// sesionesVista summarizes the active HLS sessions. Direct playback through Range (/file)
// does not go through the session manager, so it is not listed here.
func (d Deps) sesionesVista(ctx context.Context) []ui.SesionVista {
	out := []ui.SesionVista{}
	if d.Sesiones == nil {
		return out
	}
	for _, r := range d.Sesiones.Resumenes() {
		via := strings.ToUpper(r.Via)
		if k := viasClave[r.Via]; k != "" {
			via = i18n.T(ctx, k)
		}
		out = append(out, ui.SesionVista{Archivo: r.Archivo, Via: via, Desde: i18n.T(ctx, "admin.via.since", duracionTexto(time.Since(r.Desde)))})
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
func (d Deps) medidores(ctx context.Context, esc *ui.EscaneoVista) []ui.MedidorVista {
	rep := 0
	if d.Sesiones != nil {
		rep = d.Sesiones.Activas()
	}
	ms := []ui.MedidorVista{{Clave: "reproducciones", Etiqueta: i18n.T(ctx, "admin.meter.active"), Lectura: fmt.Sprint(rep), Pct: -1}}
	prog := ui.MedidorVista{Clave: "progreso", Etiqueta: i18n.T(ctx, "admin.meter.scan"), Lectura: "—", Pct: -1}
	if esc != nil && esc.Total > 0 {
		prog.Lectura = fmt.Sprintf("%d/%d", esc.Hechos, esc.Total)
		prog.Pct = min(esc.Hechos*100/esc.Total, 100)
	}
	ms = append(ms, prog)
	if a := d.Admin; a != nil {
		tam := a.tamanos()
		ms = append(ms,
			medidor("cache", i18n.T(ctx, "admin.meter.segment_cache"), tam["seg"], a.TopeSegmentos, bytesTexto(tam["seg"])+" / "+topeTexto(ctx, a.TopeSegmentos)),
			medidor("versiones", i18n.T(ctx, "admin.meter.compatible"), tam["optim"], a.OptimTope, bytesTexto(tam["optim"])+" / "+topeTexto(ctx, a.OptimTope)))
		libre := "?"
		if n, ok := espacioLibre(a.DirCache); ok {
			libre = bytesTexto(n)
		}
		ms = append(ms, ui.MedidorVista{Clave: "libre", Etiqueta: i18n.T(ctx, "admin.meter.free"), Lectura: libre, Pct: -1})
	}
	return append(ms, medidoresSistema(ctx)...)
}
