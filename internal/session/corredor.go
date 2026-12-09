// Package session runs ffmpeg to produce the fMP4 segments of ONE track: the Corredor starts the
// process, restarts it on seeks, throttles it when it runs too far ahead and hands out each
// segment ready to serve (moof+mdat only, with the tfdt corrected).
package session

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/hls"
	"github.com/PMolina00/maku/internal/playplan"
)

// ErrFueraDeRango is returned when a segment that does not exist in the rendition is requested.
var ErrFueraDeRango = errors.New("segment out of range")

// Tipo is the kind of track a corredor produces.
type Tipo int

const (
	Video Tipo = iota // remux with -c copy (segment muxer, explicit cuts)
	Audio             // copy or transcode depending on Accion (hls fMP4 muxer)
)

// Config describes the rendition a Corredor produces.
type Config struct {
	Ejecutor *ffrun.Ejecutor
	FFmpeg   string
	Entrada  string
	Stream   int // absolute index: -map 0:<Stream>
	Tipo     Tipo
	Accion   playplan.Accion // audio only
	Inicios  []float64       // start (s) of each segment
	Total    float64         // total duration (s)
	Dir      string          // own working directory (created, and removed in Cerrar)
	Espera   time.Duration   // wait limit per segment; 0 = 30 s
	Freno    time.Duration   // maximum distance produced ahead of what was requested; 0 = 60 s
}

// corrida is an ffmpeg process started at segment ini.
type corrida struct {
	proc    *ffrun.Proceso
	ini     int
	alto    int // highest segment seen with its successor on disk (see ultimo)
	cancel  context.CancelFunc
	fin     chan struct{} // closed when the process ends; err is valid afterwards
	err     error
	matada  bool  // killed by the corredor (restart or close), not a failure
	delta   int64 // audio: tfdt offset of the whole run (valid if deltaOk)
	deltaOk bool
}

func (r *corrida) viva() bool {
	select {
	case <-r.fin:
		return false
	default:
		return true
	}
}

// Corredor produces the segments of a rendition. It is safe for concurrent use.
type Corredor struct {
	cfg       Config
	arranques atomic.Int32 // ffmpeg processes started (tests check restarts)

	mu        sync.Mutex
	run       *corrida
	listos    map[int]*corrida // complete segments of runs that have finished or died
	pedido    int
	relativos bool // -segment_times after a seek are relative (see cortesRelativos)
	cabecera  []byte
	escala    uint32
	cerrado   bool
}

// Nuevo creates the corredor and its working directory. It does not start ffmpeg until the first request.
func Nuevo(cfg Config) (*Corredor, error) {
	if len(cfg.Inicios) == 0 {
		return nil, errors.New("session: the rendition has no segments")
	}
	if cfg.Espera <= 0 {
		cfg.Espera = 30 * time.Second
	}
	if cfg.Freno <= 0 {
		cfg.Freno = 60 * time.Second
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("session: create working directory: %w", err)
	}
	return &Corredor{cfg: cfg, listos: map[int]*corrida{}, relativos: cortesRelativos(cfg.FFmpeg)}, nil
}

func (c *Corredor) ruta(n int) string {
	ext := ".m4s"
	if c.cfg.Tipo == Video {
		ext = ".mp4"
	}
	return filepath.Join(c.cfg.Dir, "s"+strconv.Itoa(n)+ext)
}

func (c *Corredor) existe(n int) bool {
	_, err := os.Stat(c.ruta(n))
	return err == nil
}

var versiones sync.Map // ffmpeg path -> bool (relative cuts)

// cortesRelativos reports whether this ffmpeg interprets -segment_times relative to the first packet
// after an input -ss. Measured: 4.3.1 absolute; 7.1.5 relative. Decided by the major version
// (>= 5, or a non-numeric git version, relative); 5.x and 6.x are not measured.
func cortesRelativos(ffmpeg string) bool {
	if v, ok := versiones.Load(ffmpeg); ok {
		return v.(bool)
	}
	rel := true
	if out, err := exec.Command(ffmpeg, "-version").Output(); err == nil {
		if f := strings.Fields(string(out)); len(f) >= 3 {
			if mayor, err := strconv.Atoi(strings.SplitN(strings.TrimPrefix(f[2], "n"), ".", 2)[0]); err == nil {
				rel = mayor >= 5
			}
		}
	}
	versiones.Store(ffmpeg, rel)
	return rel
}

func seg(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

// args builds the ffmpeg command line to start at segment n (see docs/hls-segmentation-study.md).
func (c *Corredor) args(n int) []string {
	cf := c.cfg
	t := cf.Inicios[n]
	a := []string{"-v", "error", "-y"}
	if cf.Tipo == Video {
		if n > 0 {
			a = append(a, "-ss", seg(t+0.2), "-copyts")
		}
		a = append(a, "-i", cf.Entrada, "-map", "0:"+strconv.Itoa(cf.Stream), "-c", "copy", "-f", "segment")
		cortes := []string{"1000000"} // the muxer requires some cut: one out of range
		if n+1 < len(cf.Inicios) {
			cortes = nil
			// After an input -ss, ffmpeg >= 5 measures cuts from the first packet written
			// (the start keyframe of segment n) even with -copyts; 4.x takes them as absolute.
			base := 0.0
			if n > 0 && c.relativos {
				base = t
			}
			for _, i := range cf.Inicios[n+1:] {
				cortes = append(cortes, seg(i-base-0.01))
			}
		}
		return append(a, "-segment_times", strings.Join(cortes, ","), "-segment_start_number", strconv.Itoa(n),
			"-segment_format", "mp4", "-segment_format_options", "movflags=frag_keyframe+empty_moov+default_base_moof+negative_cts_offsets",
			filepath.Join(cf.Dir, "s%d.mp4"))
	}
	if n > 0 {
		a = append(a, "-ss", seg(math.Max(t-1, 0)), "-copyts")
	}
	a = append(a, "-i", cf.Entrada, "-map", "0:"+strconv.Itoa(cf.Stream))
	switch cf.Accion {
	case playplan.AFLAC:
		// Fixed s16: 24-bit sources (TrueHD, DTS-HD, PCM 24) yield a 16-bit FLAC, the most
		// MSE-compatible; some dynamic range is lost in exchange for not risking playback.
		a = append(a, "-c:a", "flac", "-sample_fmt", "s16", "-compression_level", "0", "-strict", "experimental", "-threads", "1")
	case playplan.AAAC:
		a = append(a, "-c:a", "aac", "-b:a", "192k", "-ac", "2", "-threads", "1")
	default:
		a = append(a, "-c", "copy")
	}
	if n > 0 {
		a = append(a, "-ss", seg(t-0.01))
	}
	paso := 6.0
	if len(cf.Inicios) > 1 {
		paso = cf.Inicios[1] - cf.Inicios[0]
	}
	return append(a, "-f", "hls", "-hls_segment_type", "fmp4", "-hls_playlist_type", "vod", "-hls_time", seg(paso),
		"-start_number", strconv.Itoa(n), "-hls_fmp4_init_filename", "init.mp4",
		"-hls_segment_filename", filepath.Join(cf.Dir, "s%d.m4s"), filepath.Join(cf.Dir, "p.m3u8"))
}

// ultimo returns the last complete segment of the run (ini-1 if none). A segment is complete
// if the next one exists, or if the process ended successfully and the file exists.
func (c *Corredor) ultimo(r *corrida) int {
	// alto remembers how far the run got: the cache purge may delete old segments of the
	// run, which does not make it empty.
	k := max(r.ini, r.alto)
	for k+1 < len(c.cfg.Inicios) && c.existe(k+1) {
		k++
	}
	r.alto = k
	if !r.viva() && r.err == nil && c.existe(k) {
		return k
	}
	return k - 1
}

// duena returns the run that produced segment n if it is complete on disk (or nil).
func (c *Corredor) duena(n int) *corrida {
	if r := c.listos[n]; r != nil && c.existe(n) { // the cache purge may have deleted it
		return r
	}
	if r := c.run; r != nil && n >= r.ini && n <= c.ultimo(r) {
		return r
	}
	return nil
}

// matar stops the current run (resuming it first if paused), waits for it to die and
// keeps what is complete; it deletes the last file, which may be partial.
func (c *Corredor) matar() {
	r := c.run
	if r == nil {
		return
	}
	if r.viva() {
		if r.proc.Pausado() {
			_ = r.proc.Reanudar()
		}
		r.matada = true
	}
	r.cancel()
	<-r.fin
	u := c.ultimo(r)
	for k := r.ini; k <= u; k++ {
		c.listos[k] = r
	}
	if r.err != nil && u+1 < len(c.cfg.Inicios) {
		_ = os.Remove(c.ruta(u + 1))
	}
	c.run = nil
}

// iniciar starts ffmpeg at segment n after cleaning the files it will regenerate.
func (c *Corredor) iniciar(n int) error {
	for k := n; k < len(c.cfg.Inicios); k++ {
		delete(c.listos, k)
		_ = os.Remove(c.ruta(k))
	}
	ctx, cancel := context.WithCancel(context.Background())
	p, err := c.cfg.Ejecutor.Start(ctx, ffrun.Reproduccion, c.cfg.FFmpeg, c.args(n)...)
	if err != nil {
		cancel()
		return fmt.Errorf("start ffmpeg at segment %d: %w", n, err)
	}
	r := &corrida{proc: p, ini: n, cancel: cancel, fin: make(chan struct{})}
	go func() { r.err = p.Wait(); close(r.fin) }()
	c.run = r
	c.arranques.Add(1)
	return nil
}

// frenar pauses the process if what has been produced is more than Freno ahead of what was
// requested, and resumes it when the distance drops below half. Evaluated on every request and poll.
func (c *Corredor) frenar() {
	r := c.run
	if r == nil || !r.viva() {
		return
	}
	fin := c.cfg.Total
	if u := c.ultimo(r); u+1 < len(c.cfg.Inicios) {
		fin = c.cfg.Inicios[u+1]
	}
	delante := time.Duration((fin - c.cfg.Inicios[c.pedido]) * float64(time.Second))
	switch pausado := r.proc.Pausado(); {
	case !pausado && delante > c.cfg.Freno:
		_ = r.proc.Pausar()
	case pausado && delante < c.cfg.Freno/2:
		_ = r.proc.Reanudar()
	}
}

// paso performs one iteration under c.mu: it returns the data if n is ready, or decides whether to
// keep waiting, restart ffmpeg or fail. primera marks the initial decision of the request.
func (c *Corredor) paso(n int, primera bool) ([]byte, *corrida, error) {
	if c.cerrado {
		return nil, nil, errors.New("the corredor is closed")
	}
	c.pedido = n
	c.frenar()
	if d := c.duena(n); d != nil {
		b, err := os.ReadFile(c.ruta(n))
		if err == nil {
			return b, d, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("read segment %d: %w", n, err)
		}
		// Deleted between the check and the read: treated as not produced.
	}
	r := c.run
	viva := r != nil && r.viva()
	// If the next one already exists, ffmpeg went past n: a missing n was lost and must be regenerated.
	// After the last segment of the plan there may be a leftover (audio slightly longer than the
	// video): it does not count, or ffmpeg would restart in a loop while it finishes writing.
	if viva && r.ini <= n && n <= c.ultimo(r)+2 && (n+1 >= len(c.cfg.Inicios) || !c.existe(n+1)) {
		return nil, nil, nil
	}
	if !primera && r != nil && !viva && !r.matada {
		if r.err != nil {
			return nil, nil, fmt.Errorf("ffmpeg failed producing segment %d: %w", n, r.err)
		}
		return nil, nil, fmt.Errorf("ffmpeg ended without producing segment %d", n)
	}
	c.matar()
	return nil, nil, c.iniciar(n)
}

// crudo waits (with a limit) for segment n to be complete and returns its file as is.
func (c *Corredor) crudo(ctx context.Context, n int) ([]byte, *corrida, error) {
	if n < 0 || n >= len(c.cfg.Inicios) {
		return nil, nil, fmt.Errorf("%w: %d of %d", ErrFueraDeRango, n, len(c.cfg.Inicios))
	}
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	tope := time.NewTimer(c.cfg.Espera)
	defer tope.Stop()
	for primera := true; ; primera = false {
		c.mu.Lock()
		b, r, err := c.paso(n, primera)
		c.mu.Unlock()
		if err != nil || b != nil {
			return b, r, err
		}
		select {
		case <-ctx.Done():
			return nil, nil, fmt.Errorf("waiting for segment %d: %w", n, ctx.Err())
		case <-tope.C:
			return nil, nil, fmt.Errorf("waiting for segment %d: timed out after %v", n, c.cfg.Espera)
		case <-tick.C:
		}
	}
}

// guardarCabecera caches the header (ftyp+moov) and the timescale; raw is a video segment.
func (c *Corredor) guardarCabecera(raw []byte) ([]byte, uint32, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cabecera != nil {
		return c.cabecera, c.escala, nil
	}
	var h []byte
	if c.cfg.Tipo == Video {
		var err error
		if h, _, err = hls.SepararInit(raw); err != nil {
			return nil, 0, err
		}
		h = append([]byte(nil), h...)
	} else {
		var err error
		if h, err = os.ReadFile(filepath.Join(c.cfg.Dir, "init.mp4")); err != nil {
			return nil, 0, fmt.Errorf("read init.mp4: %w", err)
		}
	}
	esc, err := hls.Timescale(h)
	if err != nil {
		return nil, 0, err
	}
	c.cabecera, c.escala = h, esc
	return h, esc, nil
}

// Init returns the header (ftyp+moov) of the rendition; it starts at segment 0 if needed.
func (c *Corredor) Init(ctx context.Context) ([]byte, error) {
	c.mu.Lock()
	h := c.cabecera
	c.mu.Unlock()
	if h != nil {
		return h, nil
	}
	// The header comes from any segment: wait for the first of whatever run exists (the one
	// a seek started), without forcing 0, so as not to fight with that segment's request.
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	tope := time.NewTimer(c.cfg.Espera)
	defer tope.Stop()
	var raw []byte
	var err error
	for primera := true; raw == nil; primera = false {
		c.mu.Lock()
		n := 0
		if c.run != nil {
			n = c.run.ini
		}
		raw, _, err = c.paso(n, primera)
		c.mu.Unlock()
		if err != nil {
			return nil, fmt.Errorf("init: %w", err)
		}
		if raw != nil {
			break
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("init: %w", ctx.Err())
		case <-tope.C:
			return nil, fmt.Errorf("init: timed out after %v", c.cfg.Espera)
		case <-tick.C:
		}
	}
	h, _, err = c.guardarCabecera(raw)
	if err != nil {
		return nil, fmt.Errorf("init: %w", err)
	}
	return h, nil
}

// Segmento returns segment n ready to serve: moof+mdat with the tfdt at its expected value.
func (c *Corredor) Segmento(ctx context.Context, n int) ([]byte, error) {
	raw, run, err := c.crudo(ctx, n)
	if err != nil {
		return nil, err
	}
	_, esc, err := c.guardarCabecera(raw)
	if err != nil {
		return nil, fmt.Errorf("segment %d: %w", n, err)
	}
	frag, err := hls.SoloFragmentos(raw)
	if err != nil {
		return nil, fmt.Errorf("segment %d: %w", n, err)
	}
	natural, err := hls.PrimerTfdt(frag)
	if err != nil {
		return nil, fmt.Errorf("segment %d: %w", n, err)
	}
	delta, err := c.deltaDe(run, n, natural, esc)
	if err != nil {
		return nil, fmt.Errorf("segment %d: %w", n, err)
	}
	if err := hls.DesplazarTfdt(frag, delta); err != nil {
		return nil, fmt.Errorf("segment %d: %w", n, err)
	}
	return frag, nil
}

// Cerrar kills the process (if any), waits for it to end and removes the directory. It is idempotent.
func (c *Corredor) Cerrar() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cerrado {
		return nil
	}
	c.cerrado = true
	c.matar()
	if err := os.RemoveAll(c.cfg.Dir); err != nil {
		return fmt.Errorf("remove working directory: %w", err)
	}
	return nil
}

// deltaDe returns the tfdt offset of segment n (first natural tfdt = natural).
// Video: each file starts at 0, so the expected tfdt of each segment is set. Audio: a single
// delta per run, computed from its first segment, which preserves the natural timing between
// consecutive segments (no overlaps or gaps).
func (c *Corredor) deltaDe(r *corrida, n int, natural uint64, esc uint32) (int64, error) {
	ini := n
	if c.cfg.Tipo == Audio {
		ini = r.ini
	}
	esperado := uint64(math.Round(c.cfg.Inicios[ini] * float64(esc)))
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cfg.Tipo == Audio && r.deltaOk {
		return r.delta, nil
	}
	if ini != n { // audio: natural tfdt of the first segment of the run
		raw, err := os.ReadFile(c.ruta(ini))
		if err != nil {
			return 0, fmt.Errorf("read the first segment of the run: %w", err)
		}
		frag, err := hls.SoloFragmentos(raw)
		if err == nil {
			natural, err = hls.PrimerTfdt(frag)
		}
		if err != nil {
			return 0, err
		}
	}
	// Signed: another ffmpeg version might write absolute tfdt (natural > expected).
	r.delta, r.deltaOk = int64(esperado)-int64(natural), true
	return r.delta, nil
}
