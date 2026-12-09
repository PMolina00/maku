// Package optim pre-generates, offline and with a single worker, an artifact containing only the
// video track re-encoded to 8-bit H.264 for videos the browser cannot decode.
// Audio and subtitles are still served from the original.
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

// Possible phases of a job.
const (
	FaseNinguno   = "ninguno"
	FasePendiente = "pendiente"
	FaseEnCurso   = "en_curso"
	FaseHecho     = "hecho"
	FaseError     = "error"
)

// Estado describes the optimization progress of a file.
type Estado struct {
	Fase       string
	Porcentaje float64
	Error      string
}

// Trabajo is an optimization request.
type Trabajo struct {
	FileID   int64
	Entrada  string
	Duracion float64 // seconds; only used to compute the percentage
}

// Opciones configures the queue.
type Opciones struct {
	Ejecutor *ffrun.Ejecutor
	FFmpeg   string
	FFprobe  string
	Dir      string
	Tope     int64 // bytes; <=0 means no limit
	Logger   *slog.Logger
}

// meta is the validity marker next to the artifact (size and mtime of the original) and its keyframe index.
type meta struct {
	Size      int64     `json:"size"`
	Mtime     int64     `json:"mtime"`
	Keyframes []float64 `json:"keyframes"`
}

type entrada struct {
	fase  string
	pct   float64
	err   string
	size  int64 // signature of the original it failed with (error only)
	mtime int64
}

// Cola runs jobs one at a time.
type Cola struct {
	o      Opciones
	mu     sync.Mutex
	estado map[int64]*entrada
	cola   []Trabajo
	aviso  chan struct{}
	wg     sync.WaitGroup
}

// Nueva creates the queue; it does nothing until Iniciar.
func Nueva(o Opciones) *Cola {
	if o.Logger == nil {
		o.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Cola{o: o, estado: map[int64]*entrada{}, aviso: make(chan struct{}, 1)}
}

// Ruta returns the artifact path for fileID (it may not exist).
func (c *Cola) Ruta(fileID int64) string {
	return filepath.Join(c.o.Dir, strconv.FormatInt(fileID, 10)+".mp4")
}

func (c *Cola) rutaMeta(fileID int64) string {
	return filepath.Join(c.o.Dir, strconv.FormatInt(fileID, 10)+".json")
}

// leerMeta returns the marker if it exists along with its artifact.
func (c *Cola) leerMeta(fileID int64) (meta, bool) {
	var m meta
	b, err := os.ReadFile(c.rutaMeta(fileID))
	if err != nil || json.Unmarshal(b, &m) != nil {
		return m, false
	}
	_, err = os.Stat(c.Ruta(fileID))
	return m, err == nil
}

// valido reports whether a complete artifact of the original's current version exists.
func (c *Cola) valido(fileID int64, original string) bool {
	m, ok := c.leerMeta(fileID)
	fi, err := os.Stat(original)
	return ok && err == nil && m.Size == fi.Size() && m.Mtime == fi.ModTime().UnixNano()
}

// Keyframes returns the keyframe index of the artifact for fileID.
func (c *Cola) Keyframes(fileID int64) ([]float64, error) {
	m, ok := c.leerMeta(fileID)
	if !ok {
		return nil, fmt.Errorf("no optimized video for file %d", fileID)
	}
	return m.Keyframes, nil
}

// Tocar updates the artifact's mtime so the purge follows recent use.
func (c *Cola) Tocar(fileID int64) {
	ahora := time.Now()
	_ = os.Chtimes(c.Ruta(fileID), ahora, ahora)
}

// Estado returns the phase of fileID; entrada is the original's path, used to validate the artifact.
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

// Encolar adds a job unless it is already pending, running, or done and valid.
// A job that failed is not retried while the original is unchanged.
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

// Iniciar deletes orphaned .tmp files and starts the worker; it ends when ctx is canceled.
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

// Esperar blocks until the worker ends (after the ctx given to Iniciar is canceled).
func (c *Cola) Esperar() { c.wg.Wait() }

// fin sets the job's final state; nil forgets it (done is inferred from disk).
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
			c.fin(t, nil) // canceled: not a failure
			return
		}
		c.o.Logger.Error("optimize video", "archivo", t.FileID, "error", err)
		c.fin(t, &entrada{fase: FaseError, err: err.Error(), size: fi.Size(), mtime: fi.ModTime().UnixNano()})
		return
	}
	c.fin(t, nil)
	c.purgar(t.FileID)
}

// argumentos builds the ffmpeg command line. Timestamps are left alone: the mp4 muxer
// normalizes them as it does for any other input.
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
		return fmt.Errorf("could not start ffmpeg: %w", err)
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
			return fmt.Errorf("ffmpeg failed: %s", ultimaLinea(es.Stderr))
		}
		return fmt.Errorf("ffmpeg failed: %w", err)
	}
	if err := os.Rename(tmp, c.Ruta(t.FileID)); err != nil {
		return fmt.Errorf("save the artifact: %w", err)
	}
	kf, err := keyframes.Indexar(ctx, c.o.FFprobe, c.Ruta(t.FileID))
	if err == nil && len(kf) == 0 {
		err = errors.New("no keyframes")
	}
	if err != nil {
		_ = os.Remove(c.Ruta(t.FileID))
		return fmt.Errorf("index the artifact: %w", err)
	}
	b, _ := json.Marshal(meta{Size: fi.Size(), Mtime: fi.ModTime().UnixNano(), Keyframes: kf})
	tmpMeta := c.rutaMeta(t.FileID) + ".tmp"
	defer os.Remove(tmpMeta)
	if err := os.WriteFile(tmpMeta, b, 0o644); err != nil {
		_ = os.Remove(c.Ruta(t.FileID))
		return fmt.Errorf("save the marker: %w", err)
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

// Artefacto describes an on-disk artifact for purge decisions.
type Artefacto struct {
	ID    int64
	Size  int64
	Mtime time.Time
}

// aPurgar returns the ids to delete (oldest first, never conservar) until
// the total fits within tope. With tope <= 0 it deletes nothing.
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

// purgar applies the cache limit after a job, without touching the one just generated.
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

// EnCurso is the job being processed.
type EnCurso struct {
	FileID     int64
	Porcentaje float64
}

// Resumen returns the running job (nil if none) and how many are waiting in the queue.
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
