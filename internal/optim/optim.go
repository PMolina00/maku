// Package optim pregenera, fuera de línea y con un único trabajador, un artefacto con solo la
// pista de vídeo recodificada a H.264 8 bits para los vídeos que el navegador no decodifica
// (arquitectura §2, vía D). El audio y los subtítulos se siguen sirviendo del original.
package optim

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/keyframes"
)

// Fases posibles de un trabajo.
const (
	FaseNinguno   = "ninguno"
	FasePendiente = "pendiente"
	FaseEnCurso   = "en_curso"
	FaseHecho     = "hecho"
	FaseError     = "error"
)

// Estado describe cómo va la optimización de un archivo.
type Estado struct {
	Fase       string
	Porcentaje float64
	Error      string
}

// Trabajo es una petición de optimización.
type Trabajo struct {
	FileID   int64
	Entrada  string
	Duracion float64 // segundos; solo sirve para calcular el porcentaje
}

// Opciones configura la cola.
type Opciones struct {
	Ejecutor *ffrun.Ejecutor
	FFmpeg   string
	FFprobe  string
	Dir      string
	Tope     int64 // bytes; <=0 sin tope
	Logger   *slog.Logger
}

// meta es el marcador de validez junto al artefacto (tamaño y mtime del original) y su índice de keyframes.
type meta struct {
	Size      int64     `json:"size"`
	Mtime     int64     `json:"mtime"`
	Keyframes []float64 `json:"keyframes"`
}

type entrada struct {
	fase  string
	pct   float64
	err   string
	size  int64 // firma del original con el que falló (solo en error)
	mtime int64
}

// Cola ejecuta los trabajos de uno en uno.
type Cola struct {
	o      Opciones
	mu     sync.Mutex
	estado map[int64]*entrada
	cola   []Trabajo
	aviso  chan struct{}
	wg     sync.WaitGroup
}

// Nueva crea la cola; no hace nada hasta Iniciar.
func Nueva(o Opciones) *Cola {
	if o.Logger == nil {
		o.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Cola{o: o, estado: map[int64]*entrada{}, aviso: make(chan struct{}, 1)}
}

// Ruta devuelve la ruta del artefacto de fileID (puede no existir).
func (c *Cola) Ruta(fileID int64) string {
	return filepath.Join(c.o.Dir, strconv.FormatInt(fileID, 10)+".mp4")
}

func (c *Cola) rutaMeta(fileID int64) string {
	return filepath.Join(c.o.Dir, strconv.FormatInt(fileID, 10)+".json")
}

// leerMeta devuelve el marcador si existe junto con su artefacto.
func (c *Cola) leerMeta(fileID int64) (meta, bool) {
	var m meta
	b, err := os.ReadFile(c.rutaMeta(fileID))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return m, false
	}
	_, err = os.Stat(c.Ruta(fileID))
	return m, err == nil
}

// valido indica si hay un artefacto completo de la versión actual del original.
func (c *Cola) valido(fileID int64, original string) bool {
	m, ok := c.leerMeta(fileID)
	fi, err := os.Stat(original)
	return ok && err == nil && m.Size == fi.Size() && m.Mtime == fi.ModTime().UnixNano()
}

// Keyframes devuelve el índice de keyframes del artefacto de fileID.
func (c *Cola) Keyframes(fileID int64) ([]float64, error) {
	m, ok := c.leerMeta(fileID)
	if !ok {
		return nil, fmt.Errorf("no hay vídeo optimizado para el archivo %d", fileID)
	}
	return m.Keyframes, nil
}

// Tocar actualiza el mtime del artefacto para que la purga sea por uso reciente.
func (c *Cola) Tocar(fileID int64) {
	ahora := time.Now()
	_ = os.Chtimes(c.Ruta(fileID), ahora, ahora)
}

// Estado devuelve la fase de fileID; entrada es la ruta del original para validar el artefacto.
func (c *Cola) Estado(fileID int64, original string) Estado {
	c.mu.Lock()
	e := c.estado[fileID]
	if e != nil {
		defer c.mu.Unlock()
		return Estado{Fase: e.fase, Porcentaje: e.pct, Error: e.err}
	}
	c.mu.Unlock()
	if c.valido(fileID, original) {
		return Estado{Fase: FaseHecho, Porcentaje: 100}
	}
	return Estado{Fase: FaseNinguno}
}

// Encolar añade un trabajo salvo que ya esté pendiente, en curso o hecho y válido.
// Un trabajo que falló no se reintenta mientras el original no cambie.
func (c *Cola) Encolar(t Trabajo) {
	fi, serr := os.Stat(t.Entrada)
	c.mu.Lock()
	defer c.mu.Unlock()
	if e := c.estado[t.FileID]; e != nil {
		reintentar := e.fase == FaseError && serr == nil && (e.size != fi.Size() || e.mtime != fi.ModTime().UnixNano())
		if !reintentar {
			return
		}
	}
	if serr == nil && c.valido(t.FileID, t.Entrada) {
		delete(c.estado, t.FileID)
		return
	}
	c.estado[t.FileID] = &entrada{fase: FasePendiente}
	c.cola = append(c.cola, t)
	select {
	case c.aviso <- struct{}{}:
	default:
	}
}

// Iniciar borra los .tmp huérfanos y arranca el trabajador; termina al cancelarse ctx.
func (c *Cola) Iniciar(ctx context.Context) {
	_ = os.MkdirAll(c.o.Dir, 0o755)
	huerfanos, _ := filepath.Glob(filepath.Join(c.o.Dir, "*.tmp"))
	for _, h := range huerfanos {
		_ = os.Remove(h)
	}
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.aviso:
			}
			for ctx.Err() == nil {
				c.mu.Lock()
				if len(c.cola) == 0 {
					c.mu.Unlock()
					break
				}
				t := c.cola[0]
				c.cola = c.cola[1:]
				c.estado[t.FileID] = &entrada{fase: FaseEnCurso}
				c.mu.Unlock()
				c.ejecutar(ctx, t)
			}
		}
	}()
}

// Esperar bloquea hasta que el trabajador termina (tras cancelar el ctx de Iniciar).
func (c *Cola) Esperar() { c.wg.Wait() }

// fin fija el estado final del trabajo; nil lo olvida (hecho se deduce del disco).
func (c *Cola) fin(t Trabajo, e *entrada) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if e == nil {
		delete(c.estado, t.FileID)
	} else {
		c.estado[t.FileID] = e
	}
}

func (c *Cola) ejecutar(ctx context.Context, t Trabajo) {
	fi, err := os.Stat(t.Entrada)
	if err != nil {
		c.fin(t, &entrada{fase: FaseError, err: "no se encuentra el archivo original"})
		return
	}
	if err := c.transcodificar(ctx, t, fi); err != nil {
		if ctx.Err() != nil {
			c.fin(t, nil) // cancelado: no es un fallo
			return
		}
		c.o.Logger.Error("optimizar vídeo", "archivo", t.FileID, "error", err)
		c.fin(t, &entrada{fase: FaseError, err: err.Error(), size: fi.Size(), mtime: fi.ModTime().UnixNano()})
		return
	}
	c.fin(t, nil)
	c.purgar(t.FileID)
}

// argumentos construye la línea de ffmpeg. No se tocan las marcas de tiempo: el muxer mp4 las
// normaliza igual que con cualquier otra entrada.
func argumentos(entrada, salida string) []string {
	return []string{"-nostdin", "-y", "-nostats", "-progress", "pipe:1", "-i", entrada,
		"-map", "0:v:0", "-an", "-sn", "-dn", "-c:v", "libx264", "-preset", "veryfast", "-crf", "22",
		"-pix_fmt", "yuv420p", "-profile:v", "high", "-vf", "scale=-2:'min(1080,ih)'",
		"-force_key_frames", "expr:gte(t,n_forced*2)", "-movflags", "+faststart", "-f", "mp4", salida}
}

func (c *Cola) transcodificar(ctx context.Context, t Trabajo, fi os.FileInfo) error {
	tmp := c.Ruta(t.FileID) + ".tmp"
	_ = os.Remove(c.rutaMeta(t.FileID))
	defer os.Remove(tmp)
	p, salida, err := c.o.Ejecutor.StartSalida(ctx, ffrun.Fondo, c.o.FFmpeg, argumentos(t.Entrada, tmp)...)
	if err != nil {
		return fmt.Errorf("no se pudo lanzar ffmpeg: %w", err)
	}
	sc := bufio.NewScanner(salida)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok || (k != "out_time_us" && k != "out_time_ms") || t.Duracion <= 0 {
			continue
		}
		if us, err := strconv.ParseFloat(v, 64); err == nil {
			c.mu.Lock()
			if e := c.estado[t.FileID]; e != nil {
				e.pct = min(99, max(0, us/1e6/t.Duracion*100))
			}
			c.mu.Unlock()
		}
	}
	_ = salida.Close()
	if err := p.Wait(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var es *ffrun.ErrorSalida
		if errors.As(err, &es) {
			return fmt.Errorf("ffmpeg falló: %s", ultimaLinea(es.Stderr))
		}
		return fmt.Errorf("ffmpeg falló: %w", err)
	}
	if err := os.Rename(tmp, c.Ruta(t.FileID)); err != nil {
		return fmt.Errorf("guardar el artefacto: %w", err)
	}
	kf, err := keyframes.Indexar(ctx, c.o.FFprobe, c.Ruta(t.FileID))
	if err == nil && len(kf) == 0 {
		err = errors.New("sin keyframes")
	}
	if err != nil {
		_ = os.Remove(c.Ruta(t.FileID))
		return fmt.Errorf("indexar el artefacto: %w", err)
	}
	b, _ := json.Marshal(meta{Size: fi.Size(), Mtime: fi.ModTime().UnixNano(), Keyframes: kf})
	tmpMeta := c.rutaMeta(t.FileID) + ".tmp"
	defer os.Remove(tmpMeta)
	if err := os.WriteFile(tmpMeta, b, 0o644); err != nil {
		_ = os.Remove(c.Ruta(t.FileID))
		return fmt.Errorf("guardar el marcador: %w", err)
	}
	return os.Rename(tmpMeta, c.rutaMeta(t.FileID))
}

func ultimaLinea(b []byte) string {
	l := strings.Split(strings.TrimSpace(string(b)), "\n")
	s := strings.TrimSpace(l[len(l)-1])
	if s == "" {
		return "error desconocido"
	}
	return s[:min(len(s), 200)]
}

// Artefacto describe un artefacto en disco para decidir la purga.
type Artefacto struct {
	ID    int64
	Size  int64
	Mtime time.Time
}

// aPurgar devuelve los ids a borrar (los más antiguos primero, nunca conservar) hasta que
// la suma quede dentro de tope. Con tope <= 0 no borra nada.
func aPurgar(arts []Artefacto, tope, conservar int64) []int64 {
	if tope <= 0 {
		return nil
	}
	var total int64
	for _, a := range arts {
		total += a.Size
	}
	ord := slices.Clone(arts)
	slices.SortFunc(ord, func(a, b Artefacto) int { return a.Mtime.Compare(b.Mtime) })
	var res []int64
	for _, a := range ord {
		if total <= tope {
			break
		}
		if a.ID == conservar {
			continue
		}
		res = append(res, a.ID)
		total -= a.Size
	}
	return res
}

// purgar aplica el tope de caché tras un trabajo, sin tocar el recién generado.
func (c *Cola) purgar(conservar int64) {
	archivos, _ := filepath.Glob(filepath.Join(c.o.Dir, "*.mp4"))
	var arts []Artefacto
	for _, f := range archivos {
		id, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(f), ".mp4"), 10, 64)
		fi, err2 := os.Stat(f)
		if err != nil || err2 != nil {
			continue
		}
		tam := fi.Size()
		if mi, err := os.Stat(c.rutaMeta(id)); err == nil {
			tam += mi.Size()
		}
		arts = append(arts, Artefacto{id, tam, fi.ModTime()})
	}
	for _, id := range aPurgar(arts, c.o.Tope, conservar) {
		_ = os.Remove(c.rutaMeta(id))
		_ = os.Remove(c.Ruta(id))
	}
}

// EnCurso es el trabajo que se está procesando.
type EnCurso struct {
	FileID     int64
	Porcentaje float64
}

// Resumen devuelve el trabajo en curso (nil si no hay) y cuántos esperan en la cola.
func (c *Cola) Resumen() (*EnCurso, int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var cur *EnCurso
	for id, e := range c.estado {
		if e.fase == FaseEnCurso {
			cur = &EnCurso{FileID: id, Porcentaje: e.pct}
			break
		}
	}
	return cur, len(c.cola)
}
