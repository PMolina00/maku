// Package session ejecuta ffmpeg para producir los segmentos fMP4 de UNA pista (arquitectura §3):
// el Corredor lanza el proceso, lo reinicia en los saltos (seek), lo frena si va muy adelantado y
// entrega cada segmento listo para servir (solo moof+mdat, con el tfdt corregido).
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

// ErrFueraDeRango se devuelve al pedir un segmento que no existe en la rendition.
var ErrFueraDeRango = errors.New("segmento fuera de rango")

// Tipo es la clase de pista que produce un corredor.
type Tipo int

const (
	Video Tipo = iota // remux con -c copy (muxer segment, cortes explícitos)
	Audio             // copy o transcodificación según Accion (muxer hls fMP4)
)

// Config describe la rendition que produce un Corredor.
type Config struct {
	Ejecutor *ffrun.Ejecutor
	FFmpeg   string
	Entrada  string
	Stream   int // índice absoluto: -map 0:<Stream>
	Tipo     Tipo
	Accion   playplan.Accion // solo audio
	Inicios  []float64       // inicio (s) de cada segmento
	Total    float64         // duración total (s)
	Dir      string          // directorio de trabajo propio (se crea y se borra en Cerrar)
	Espera   time.Duration   // tope de espera por segmento; 0 = 30 s
	Freno    time.Duration   // distancia máxima producida por delante de lo pedido; 0 = 60 s
}

// corrida es un proceso ffmpeg lanzado desde el segmento ini.
type corrida struct {
	proc    *ffrun.Proceso
	ini     int
	alto    int // mayor segmento visto con su siguiente en disco (ver ultimo)
	cancel  context.CancelFunc
	fin     chan struct{} // se cierra al terminar el proceso; err es válido después
	err     error
	matada  bool  // la mató el corredor (reinicio o cierre), no es un fallo
	delta   int64 // audio: desplazamiento de tfdt de toda la corrida (válido si deltaOk)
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

// Corredor produce los segmentos de una rendition. Es seguro para uso concurrente.
type Corredor struct {
	cfg       Config
	arranques atomic.Int32 // procesos ffmpeg lanzados (los tests comprueban los reinicios)

	mu        sync.Mutex
	run       *corrida
	listos    map[int]*corrida // segmentos completos de corridas ya terminadas o muertas
	pedido    int
	relativos bool // los -segment_times tras un seek son relativos (ver cortesRelativos)
	cabecera  []byte
	escala    uint32
	cerrado   bool
}

// Nuevo crea el corredor y su directorio de trabajo. No lanza ffmpeg hasta el primer pedido.
func Nuevo(cfg Config) (*Corredor, error) {
	if len(cfg.Inicios) == 0 {
		return nil, errors.New("sesión: la rendition no tiene segmentos")
	}
	if cfg.Espera <= 0 {
		cfg.Espera = 30 * time.Second
	}
	if cfg.Freno <= 0 {
		cfg.Freno = 60 * time.Second
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, fmt.Errorf("sesión: crear directorio de trabajo: %w", err)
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

var versiones sync.Map // ruta de ffmpeg -> bool (cortes relativos)

// cortesRelativos indica si este ffmpeg interpreta -segment_times relativos al primer paquete tras
// un -ss de entrada. Medido: 4.3.1 absolutos; 7.1.5 relativos. Se decide por la versión mayor
// (>= 5, o una versión no numérica de git, relativos); 5.x y 6.x no están medidos.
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

// args construye la línea de ffmpeg para arrancar en el segmento n (ver docs/spikes/sp3.md).
func (c *Corredor) args(n int) []string {
	cf := c.cfg
	t := cf.Inicios[n]
	a := []string{"-v", "error", "-y"}
	if cf.Tipo == Video {
		if n > 0 {
			a = append(a, "-ss", seg(t+0.2), "-copyts")
		}
		a = append(a, "-i", cf.Entrada, "-map", "0:"+strconv.Itoa(cf.Stream), "-c", "copy", "-f", "segment")
		cortes := []string{"1000000"} // el muxer exige algún corte: uno fuera de rango
		if n+1 < len(cf.Inicios) {
			cortes = nil
			// Tras un -ss de entrada, ffmpeg >= 5 mide los cortes desde el primer paquete escrito
			// (el keyframe de inicio del segmento n) aunque haya -copyts; el 4.x los toma absolutos.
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
		// s16 fijo: las fuentes de 24 bits (TrueHD, DTS-HD, PCM 24) dan un FLAC de 16 bits, el más
		// compatible con MSE; se pierde algo de rango dinámico a cambio de no arriesgar la reproducción.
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

// ultimo devuelve el último segmento completo de la corrida (ini-1 si ninguno). Un segmento está
// completo si existe el siguiente o si el proceso terminó con éxito y existe el archivo.
func (c *Corredor) ultimo(r *corrida) int {
	// alto recuerda hasta dónde se llegó: la purga de caché puede borrar segmentos antiguos de
	// la corrida y no por eso hay que darla por vacía.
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

// duena devuelve la corrida que produjo el segmento n si está completo en disco (o nil).
func (c *Corredor) duena(n int) *corrida {
	if r := c.listos[n]; r != nil && c.existe(n) { // la purga de caché puede haberlo borrado
		return r
	}
	if r := c.run; r != nil && n >= r.ini && n <= c.ultimo(r) {
		return r
	}
	return nil
}

// matar detiene la corrida actual (reanudándola antes si está pausada), espera a que muera y
// conserva lo completo; borra el último archivo, que puede estar a medias.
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

// iniciar lanza ffmpeg en el segmento n tras limpiar los archivos que va a regenerar.
func (c *Corredor) iniciar(n int) error {
	for k := n; k < len(c.cfg.Inicios); k++ {
		delete(c.listos, k)
		_ = os.Remove(c.ruta(k))
	}
	ctx, cancel := context.WithCancel(context.Background())
	p, err := c.cfg.Ejecutor.Start(ctx, ffrun.Reproduccion, c.cfg.FFmpeg, c.args(n)...)
	if err != nil {
		cancel()
		return fmt.Errorf("lanzar ffmpeg en el segmento %d: %w", n, err)
	}
	r := &corrida{proc: p, ini: n, cancel: cancel, fin: make(chan struct{})}
	go func() { r.err = p.Wait(); close(r.fin) }()
	c.run = r
	c.arranques.Add(1)
	return nil
}

// frenar pausa el proceso si lo producido va más de Freno por delante de lo pedido y lo reanuda
// cuando la distancia baja de la mitad. Se evalúa en cada petición y en cada sondeo.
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

// paso hace una iteración bajo c.mu: devuelve los datos si n está listo, o decide si seguir
// esperando, reiniciar ffmpeg o fallar. primera indica la decisión inicial de la petición.
func (c *Corredor) paso(n int, primera bool) ([]byte, *corrida, error) {
	if c.cerrado {
		return nil, nil, errors.New("el corredor está cerrado")
	}
	c.pedido = n
	c.frenar()
	if d := c.duena(n); d != nil {
		b, err := os.ReadFile(c.ruta(n))
		if err == nil {
			return b, d, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, nil, fmt.Errorf("leer segmento %d: %w", n, err)
		}
		// Borrado entre la comprobación y la lectura: se trata como no producido.
	}
	r := c.run
	viva := r != nil && r.viva()
	// Si ya existe el siguiente, ffmpeg ya pasó por n: un n ausente se perdió y hay que regenerarlo.
	// Tras el último segmento del plan puede haber un sobrante (audio algo más largo que el
	// vídeo): no cuenta, o se reiniciaría ffmpeg en bucle mientras termina de escribir.
	if viva && r.ini <= n && n <= c.ultimo(r)+2 && (n+1 >= len(c.cfg.Inicios) || !c.existe(n+1)) {
		return nil, nil, nil
	}
	if !primera && r != nil && !viva && !r.matada {
		if r.err != nil {
			return nil, nil, fmt.Errorf("ffmpeg falló produciendo el segmento %d: %w", n, r.err)
		}
		return nil, nil, fmt.Errorf("ffmpeg terminó sin producir el segmento %d", n)
	}
	c.matar()
	return nil, nil, c.iniciar(n)
}

// crudo espera (con tope) a que el segmento n esté completo y devuelve su archivo tal cual.
func (c *Corredor) crudo(ctx context.Context, n int) ([]byte, *corrida, error) {
	if n < 0 || n >= len(c.cfg.Inicios) {
		return nil, nil, fmt.Errorf("%w: %d de %d", ErrFueraDeRango, n, len(c.cfg.Inicios))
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
			return nil, nil, fmt.Errorf("esperando el segmento %d: %w", n, ctx.Err())
		case <-tope.C:
			return nil, nil, fmt.Errorf("esperando el segmento %d: se agotó el tope de %v", n, c.cfg.Espera)
		case <-tick.C:
		}
	}
}

// guardarCabecera cachea la cabecera (ftyp+moov) y el timescale; raw es un segmento de vídeo.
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
			return nil, 0, fmt.Errorf("leer init.mp4: %w", err)
		}
	}
	esc, err := hls.Timescale(h)
	if err != nil {
		return nil, 0, err
	}
	c.cabecera, c.escala = h, esc
	return h, esc, nil
}

// Init devuelve la cabecera (ftyp+moov) de la rendition; arranca en el segmento 0 si hace falta.
func (c *Corredor) Init(ctx context.Context) ([]byte, error) {
	c.mu.Lock()
	h := c.cabecera
	c.mu.Unlock()
	if h != nil {
		return h, nil
	}
	// La cabecera sale de cualquier segmento: se espera al primero de la corrida que haya (la
	// que arrancó un seek), sin forzar el 0, para no pelearse con la petición de ese segmento.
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
			return nil, fmt.Errorf("init: se agotó el tope de %v", c.cfg.Espera)
		case <-tick.C:
		}
	}
	h, _, err = c.guardarCabecera(raw)
	if err != nil {
		return nil, fmt.Errorf("init: %w", err)
	}
	return h, nil
}

// Segmento devuelve el segmento n listo para servir: moof+mdat con el tfdt en su valor esperado.
func (c *Corredor) Segmento(ctx context.Context, n int) ([]byte, error) {
	raw, run, err := c.crudo(ctx, n)
	if err != nil {
		return nil, err
	}
	_, esc, err := c.guardarCabecera(raw)
	if err != nil {
		return nil, fmt.Errorf("segmento %d: %w", n, err)
	}
	frag, err := hls.SoloFragmentos(raw)
	if err != nil {
		return nil, fmt.Errorf("segmento %d: %w", n, err)
	}
	natural, err := hls.PrimerTfdt(frag)
	if err != nil {
		return nil, fmt.Errorf("segmento %d: %w", n, err)
	}
	delta, err := c.deltaDe(run, n, natural, esc)
	if err != nil {
		return nil, fmt.Errorf("segmento %d: %w", n, err)
	}
	if err := hls.DesplazarTfdt(frag, delta); err != nil {
		return nil, fmt.Errorf("segmento %d: %w", n, err)
	}
	return frag, nil
}

// Cerrar mata el proceso (si existe), espera a que termine y borra el directorio. Es idempotente.
func (c *Corredor) Cerrar() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cerrado {
		return nil
	}
	c.cerrado = true
	c.matar()
	if err := os.RemoveAll(c.cfg.Dir); err != nil {
		return fmt.Errorf("borrar directorio de trabajo: %w", err)
	}
	return nil
}

// deltaDe devuelve el desplazamiento de tfdt del segmento n (primer tfdt natural = natural).
// Vídeo: cada archivo parte de 0, así que se fija el tfdt esperado de cada segmento. Audio: un
// único delta por corrida, calculado con su primer segmento, que conserva la temporización
// natural entre segmentos consecutivos (sin solapes ni huecos).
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
	if ini != n { // audio: tfdt natural del primer segmento de la corrida
		raw, err := os.ReadFile(c.ruta(ini))
		if err != nil {
			return 0, fmt.Errorf("leer el primer segmento de la corrida: %w", err)
		}
		frag, err := hls.SoloFragmentos(raw)
		if err == nil {
			natural, err = hls.PrimerTfdt(frag)
		}
		if err != nil {
			return 0, err
		}
	}
	// Con signo: otra versión de ffmpeg podría escribir tfdt absolutos (natural > esperado).
	r.delta, r.deltaOk = int64(esperado)-int64(natural), true
	return r.delta, nil
}
