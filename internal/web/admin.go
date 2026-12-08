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

// AdminDeps son los datos de solo lectura de la página /admin; ninguno incluye secretos.
type AdminDeps struct {
	EstadoEscaneo func() scan.Estado // nil = sección de escaneo no disponible
	Version       string             // vacío = se omite
	FFmpeg        string
	Escuchar      []string
	DirCache      string
	DirDatos      string
	TopeSegmentos int64 // bytes; 0 = sin tope
	OptimTope     int64
	OptimAuto     bool
	TMDBActivo    bool
	cache         adminCache
}

// adminCache evita recorrer los directorios y lanzar ffmpeg en cada refresco.
type adminCache struct {
	mu      sync.Mutex
	hasta   time.Time
	tamanos map[string]int64
	ffmpeg  string
}

var inicioProceso = time.Now()

// tamanoDir suma el tamaño de los archivos de un directorio (0 si no existe).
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

// tamanos devuelve el tamaño de cada caché, recalculado como mucho cada 30 s.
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
	// Subtítulos ya extraídos: directorios con listo.json.
	listos, _ := filepath.Glob(filepath.Join(a.DirCache, "subs", "*", "listo.json"))
	t["subs_listos"] = int64(len(listos))
	c.tamanos, c.hasta = t, time.Now().Add(30*time.Second)
	return t
}

// versionFFmpeg devuelve la primera línea de `ffmpeg -version` (cacheada).
func (a *AdminDeps) versionFFmpeg() string {
	c := &a.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ffmpeg == "" && a.FFmpeg != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		out, err := exec.CommandContext(ctx, a.FFmpeg, "-version").Output()
		c.ffmpeg = "desconocida"
		if err == nil {
			c.ffmpeg, _, _ = strings.Cut(strings.TrimSpace(string(out)), "\n")
		}
	}
	if c.ffmpeg == "" {
		return "No disponible"
	}
	return c.ffmpeg
}

// bytesTexto formatea bytes en KB, MB o GB.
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

// duracionTexto formatea una duración como "2 h 05 min", "3 min 04 s" o "12 s".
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
	return t.Local().Format("02/01/2006 15:04:05")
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
		return "sin tope"
	}
	return bytesTexto(n)
}

var fasesTexto = map[string]string{
	scan.FaseInactivo:    "Sin actividad",
	scan.FaseRecorriendo: "Recorriendo carpetas",
	scan.FasePreparando:  "Preparando archivos",
	scan.FaseSubtitulos:  "Extrayendo subtítulos",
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
	lamp, lampTxt := "idle", "En reposo"
	switch {
	case e.Fase == scan.FaseRecorriendo:
		lamp, lampTxt = "live", "Escaneando"
	case e.Fase == scan.FasePreparando || e.Fase == scan.FaseSubtitulos:
		lamp, lampTxt = "live", "Preparando"
	case e.Errores > 0:
		lamp, lampTxt = "caution", "Con errores"
	}
	v := &ui.EscaneoVista{Fase: e.Fase, FaseTexto: txt, Archivo: e.ArchivoActual, Lampara: lamp, LamparaTexto: lampTxt, Hechos: e.Hechos, Total: e.Total, PuedeEscanear: puede,
		Filas: []ui.Fila{
			k("inicio", "Inicio del ciclo", horaTexto(e.Inicio)), k("fin", "Fin del ciclo", horaTexto(e.Fin)), k("duracion", "Duración", dur),
			k("progreso", "Progreso", fmt.Sprintf("%d / %d", e.Hechos, e.Total)),
			k("nuevos", "Nuevos", n(r.Nuevos)), k("actualizados", "Modificados", n(r.Actualizados)), k("sin_cambios", "Sin cambios", n(r.SinCambios)),
			k("borrados", "Borrados", n(r.Borrados)), k("sin_clasificar", "Sin clasificar", n(r.SinClasificar)),
			k("errores_recorrido", "Errores del recorrido", n(r.Errores)), k("errores_ciclo", "Errores del ciclo", n(e.Errores)),
		}}
	for _, x := range e.UltimosErrores {
		v.Errores = append(v.Errores, ui.ErrorVista{Archivo: x.Archivo, Error: x.Error})
	}
	return v
}

// jsonEscaneo aplana la sección de escaneo para admin.js: cada Clave de las filas es una propiedad.
func jsonEscaneo(v *ui.EscaneoVista) map[string]any {
	m := map[string]any{"lampara": v.Lampara, "lampara_texto": v.LamparaTexto, "fase": v.Fase, "fase_texto": v.FaseTexto, "archivo": v.Archivo, "hechos": v.Hechos, "total": v.Total}
	for _, f := range v.Filas {
		m[f.Clave] = f.Valor
	}
	return m
}

// secciones calcula las demás secciones; las que no pueden calcularse quedan con Filas nil.
func (d Deps) secciones(a *AdminDeps) []ui.SeccionVista {
	sino := func(b bool) string {
		if b {
			return "Activado"
		}
		return "Desactivado"
	}
	var bib, met, opt, alm, sis ui.SeccionVista
	bib.Titulo, met.Titulo, opt.Titulo, alm.Titulo, sis.Titulo = "Biblioteca", "Metadatos", "Versiones compatibles", "Almacenamiento", "Sistema"
	tam := a.tamanos()

	if d.Store != nil {
		if r, err := d.Store.ResumenBiblioteca(); err == nil {
			bib.Filas = []ui.Fila{
				fila("Películas", fmt.Sprint(r.Peliculas)), fila("Series", fmt.Sprint(r.Series)), fila("Sin clasificar", fmt.Sprint(r.SinClasificar)),
				fila("Temporadas", fmt.Sprint(r.Temporadas)), fila("Episodios", fmt.Sprint(r.Episodios)), fila("Archivos", fmt.Sprint(r.Archivos)),
				fila("Preparados", fmt.Sprintf("%d de %d (%d pendientes)", r.Preparados, r.Archivos, r.Archivos-r.Preparados)),
				fila("Subtítulos extraídos", fmt.Sprintf("%d de %d archivos con subtítulos", min(tam["subs_listos"], r.ConSubs), r.ConSubs)),
				fila("Duración total", duracionTexto(time.Duration(r.Duracion*float64(time.Second)))), fila("Tamaño total", bytesTexto(r.Bytes)),
			}
		}
		if r, err := d.Store.ResumenMeta(); err == nil {
			met.Filas = []ui.Fila{
				fila("TMDB", sino(a.TMDBActivo)), fila("Identificados", fmt.Sprintf("%d (%d con imágenes descargadas)", r.Identificados, r.ConImagenes)),
				fila("No encontrados", fmt.Sprint(len(r.NoEncontrados))), fila("Pendientes", fmt.Sprint(r.Pendientes)),
				fila("Series con episodios completos", fmt.Sprintf("%d de %d", r.SeriesCompletas, r.SeriesTotal)),
			}
			met.Aviso = "Títulos no encontrados"
			for _, t := range r.NoEncontrados {
				met.Lista = append(met.Lista, ui.ItemLista{Texto: strings.TrimSpace(t.Name + " " + anioTexto(t.Year)), Href: fmt.Sprintf("/title/%d/identificar", t.ID)})
			}
		}
	}

	opt.Filas = []ui.Fila{fila("Modo automático", sino(a.OptimAuto)), fila("Artefactos", bytesTexto(tam["optim"])+" en disco"), fila("Tope", topeTexto(a.OptimTope))}
	if c, ok := d.Optim.(interface {
		Resumen() (*optim.EnCurso, int)
	}); ok {
		cur, esperan := c.Resumen()
		trabajo := "Ninguno"
		if cur != nil {
			trabajo = fmt.Sprintf("Archivo %d (%.0f %%)", cur.FileID, cur.Porcentaje)
		}
		opt.Filas = append(opt.Filas, fila("En curso", trabajo), fila("En cola", fmt.Sprint(esperan)))
	}

	libre := "desconocido"
	if n, ok := espacioLibre(a.DirCache); ok {
		libre = bytesTexto(n)
	}
	alm.Filas = []ui.Fila{
		fila("Segmentos", fmt.Sprintf("%s (tope %s)", bytesTexto(tam["seg"]), topeTexto(a.TopeSegmentos))),
		fila("Subtítulos y fuentes", bytesTexto(tam["subs"])),
		fila("Versiones compatibles", fmt.Sprintf("%s (tope %s)", bytesTexto(tam["optim"]), topeTexto(a.OptimTope))),
		fila("Imágenes", bytesTexto(tam["img"])), fila("Base de datos", bytesTexto(tam["db"])), fila("Espacio libre en el disco de la caché", libre),
	}

	for _, r := range d.Raices {
		estado := "accesible"
		if i, err := os.Stat(r); err != nil || !i.IsDir() {
			estado = "no accesible"
		}
		sis.Filas = append(sis.Filas, fila("Raíz", r+" ("+estado+")"))
	}
	if a.Version != "" {
		sis.Filas = append(sis.Filas, fila("Versión de maku", a.Version))
	}
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	sis.Filas = append(sis.Filas, fila("ffmpeg", a.versionFFmpeg()), fila("Escucha en", strings.Join(a.Escuchar, ", ")),
		fila("Tiempo en marcha", duracionTexto(time.Since(inicioProceso))), fila("Memoria del proceso", fmt.Sprintf("%.0f MB", float64(ms.Sys)/(1<<20))))
	if d.Sesiones != nil {
		sis.Filas = append(sis.Filas, fila("Sesiones de reproducción activas", fmt.Sprint(d.Sesiones.Activas())))
	}
	return []ui.SeccionVista{bib, met, opt, alm, sis}
}

// escaneoDe devuelve la sección de escaneo, o nil si no hay servicio.
func (d Deps) escaneoDe() *ui.EscaneoVista {
	if d.Admin == nil || d.Admin.EstadoEscaneo == nil {
		return nil
	}
	return escaneoVista(d.Admin.EstadoEscaneo(), d.PedirEscaneo != nil)
}

// registrarAdmin añade GET /admin, POST /admin/escanear y GET /api/admin/estado (sesión obligatoria).
func registrarAdmin(mux *http.ServeMux, d Deps) {
	mux.HandleFunc("GET /admin", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		v := ui.AdminVista{Escaneo: d.escaneoDe(), JS: assets.URLAdmin, Sesiones: d.sesionesVista()}
		v.Medidores = d.medidores(v.Escaneo)
		if d.Admin != nil {
			v.Secciones = d.secciones(d.Admin)
		} else {
			for _, t := range []string{"Biblioteca", "Metadatos", "Versiones compatibles", "Almacenamiento", "Sistema"} {
				v.Secciones = append(v.Secciones, ui.SeccionVista{Titulo: t})
			}
		}
		pintar(w, r, http.StatusOK, ui.Admin(assets.URLCSS, v))
	}))
	mux.HandleFunc("POST /admin/escanear", exigirPermiso("administrar", func(w http.ResponseWriter, r *http.Request) {
		if d.PedirEscaneo == nil {
			http.Error(w, "escáner no disponible", http.StatusServiceUnavailable)
			return
		}
		d.PedirEscaneo()
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
	}))
	mux.HandleFunc("GET /api/admin/estado", exigirPermiso("administrar", func(w http.ResponseWriter, _ *http.Request) {
		esc := d.escaneoDe()
		if esc == nil {
			http.Error(w, "escáner no disponible", http.StatusServiceUnavailable)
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

// viasTexto son las etiquetas de la vía de cada sesión HLS.
var viasTexto = map[string]string{
	"remux":   "REMUX",
	"audio":   "AUDIO TRANSCODIFICADO",
	"version": "VERSIÓN COMPATIBLE",
}

// sesionesVista resume las sesiones HLS activas. La reproducción directa por Range (/file)
// no pasa por el gestor de sesiones y por eso no figura aquí.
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
		out = append(out, ui.SesionVista{Archivo: r.Archivo, Via: via, Desde: "desde hace " + duracionTexto(time.Since(r.Desde))})
	}
	return out
}

// medidor arma una tarjeta con medidor si hay tope; por encima del 80 % pasa a precaución.
func medidor(clave, etiqueta string, usado, tope int64, lectura string) ui.MedidorVista {
	m := ui.MedidorVista{Clave: clave, Etiqueta: etiqueta, Lectura: lectura, Pct: -1}
	if tope > 0 {
		m.Pct = int(min(usado*100/tope, 100))
		m.Precaucion = m.Pct >= 80
	}
	return m
}

// medidores calcula la fila de medidores del panel con datos que maku ya tiene.
func (d Deps) medidores(esc *ui.EscaneoVista) []ui.MedidorVista {
	rep := 0
	if d.Sesiones != nil {
		rep = d.Sesiones.Activas()
	}
	ms := []ui.MedidorVista{{Clave: "reproducciones", Etiqueta: "Reproducciones activas", Lectura: fmt.Sprint(rep), Pct: -1}}
	prog := ui.MedidorVista{Clave: "progreso", Etiqueta: "Escaneo y preparación", Lectura: "—", Pct: -1}
	if esc != nil && esc.Total > 0 {
		prog.Lectura = fmt.Sprintf("%d/%d", esc.Hechos, esc.Total)
		prog.Pct = min(esc.Hechos*100/esc.Total, 100)
	}
	ms = append(ms, prog)
	if a := d.Admin; a != nil {
		tam := a.tamanos()
		ms = append(ms,
			medidor("cache", "Caché de segmentos", tam["seg"], a.TopeSegmentos, bytesTexto(tam["seg"])+" / "+topeTexto(a.TopeSegmentos)),
			medidor("versiones", "Versiones compatibles", tam["optim"], a.OptimTope, bytesTexto(tam["optim"])+" / "+topeTexto(a.OptimTope)))
		libre := "?"
		if n, ok := espacioLibre(a.DirCache); ok {
			libre = bytesTexto(n)
		}
		ms = append(ms, ui.MedidorVista{Clave: "libre", Etiqueta: "Espacio libre", Lectura: libre, Pct: -1})
	}
	return append(ms, medidoresSistema()...)
}
