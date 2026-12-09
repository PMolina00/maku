package ffrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
)

// Clase defines the priority and concurrency category of a process.
type Clase string

const (
	Reproduccion Clase = "reproduccion"
	Fondo        Clase = "fondo"
)

// String returns the string representation of the class.
func (c Clase) String() string {
	return string(c)
}

// Prioridad defines the nice and ionice values for a process class.
type Prioridad struct {
	Nice   int
	IOPrio int
}

// ionice classes on Linux.
const (
	IOPrioClassNone = 0
	IOPrioClassRT   = 1
	IOPrioClassBE   = 2
	IOPrioClassIdle = 3
)

// IOPrioValor builds the integer ionice value from the class and the data (0-7).
func IOPrioValor(clase, dato int) int {
	return (clase << 13) | (dato & 0x1fff)
}

// Config defines the concurrency limits and priorities per class.
type Config struct {
	Limites     map[Clase]int
	Prioridades map[Clase]Prioridad
}

// DefaultConfig returns the default configuration:
// Reproduccion: limit 4, nice 0, ionice best-effort 0.
// Fondo: limit 1, nice 10, ionice best-effort 7.
func DefaultConfig() Config {
	return Config{
		Limites: map[Clase]int{
			Reproduccion: 4,
			Fondo:        1,
		},
		Prioridades: map[Clase]Prioridad{
			Reproduccion: {
				Nice:   0,
				IOPrio: IOPrioValor(IOPrioClassBE, 0),
			},
			Fondo: {
				Nice:   10,
				IOPrio: IOPrioValor(IOPrioClassBE, 7),
			},
		},
	}
}

// LimiteStderr is the maximum size in bytes of the circular buffer that captures stderr.
const LimiteStderr = 8192

// ErrorSalida represents a process failure when its exit code is non-zero.
type ErrorSalida struct {
	Codigo int
	Stderr []byte
	Err    error
}

func (e *ErrorSalida) Error() string {
	if len(e.Stderr) > 0 {
		return fmt.Sprintf("process exited with code %d: %s", e.Codigo, string(e.Stderr))
	}
	return fmt.Sprintf("process exited with code %d", e.Codigo)
}

func (e *ErrorSalida) Unwrap() error {
	return e.Err
}

// bufferCircular keeps the last bytes written in a bounded circular buffer.
type bufferCircular struct {
	mu    sync.Mutex
	buf   []byte
	tam   int
	pos   int
	lleno bool
}

func nuevoBufferCircular(tam int) *bufferCircular {
	if tam <= 0 {
		tam = LimiteStderr
	}
	return &bufferCircular{
		buf: make([]byte, tam),
		tam: tam,
	}
}

func (b *bufferCircular) Write(p []byte) (n int, err error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	n = len(p)
	if n == 0 {
		return 0, nil
	}

	if n >= b.tam {
		copy(b.buf, p[n-b.tam:])
		b.pos = 0
		b.lleno = true
		return n, nil
	}

	espacioFinal := b.tam - b.pos
	if n <= espacioFinal {
		copy(b.buf[b.pos:], p)
		b.pos += n
		if b.pos == b.tam {
			b.pos = 0
			b.lleno = true
		}
	} else {
		copy(b.buf[b.pos:], p[:espacioFinal])
		resto := p[espacioFinal:]
		copy(b.buf[0:], resto)
		b.pos = len(resto)
		b.lleno = true
	}

	return n, nil
}

func (b *bufferCircular) Bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.lleno {
		res := make([]byte, b.pos)
		copy(res, b.buf[:b.pos])
		return res
	}

	res := make([]byte, b.tam)
	if b.pos == 0 {
		copy(res, b.buf)
		return res
	}
	n := copy(res, b.buf[b.pos:])
	copy(res[n:], b.buf[:b.pos])
	return res
}

// semaforo implements a counting semaphore using a buffered channel.
type semaforo struct {
	ch chan struct{}
}

func nuevoSemaforo(n int) *semaforo {
	if n <= 0 {
		n = 1
	}
	return &semaforo{
		ch: make(chan struct{}, n),
	}
}

func (s *semaforo) Adquirir(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case s.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *semaforo) Liberar() {
	select {
	case <-s.ch:
	default:
	}
}

// Ejecutor manages process execution by class with semaphores and priorities.
type Ejecutor struct {
	cfg                   Config
	mu                    sync.RWMutex
	semaforos             map[Clase]*semaforo
	reproduccionesActivas int
	procesosFondo         map[*Proceso]struct{}
}

// New creates an Ejecutor applying the given configuration or the defaults.
func New(cfg Config) *Ejecutor {
	def := DefaultConfig()

	resolved := Config{
		Limites:     make(map[Clase]int),
		Prioridades: make(map[Clase]Prioridad),
	}

	// Default limits for known classes when not specified.
	for _, clase := range []Clase{Reproduccion, Fondo} {
		lim := def.Limites[clase]
		if cfg.Limites != nil && cfg.Limites[clase] > 0 {
			lim = cfg.Limites[clase]
		}
		resolved.Limites[clase] = lim
	}

	// Copy any other limits defined in cfg.
	if cfg.Limites != nil {
		for k, v := range cfg.Limites {
			if v > 0 {
				resolved.Limites[k] = v
			}
		}
	}

	// Default priorities for known classes when not specified.
	for _, clase := range []Clase{Reproduccion, Fondo} {
		prio := def.Prioridades[clase]
		if cfg.Prioridades != nil {
			if p, ok := cfg.Prioridades[clase]; ok {
				prio = p
			}
		}
		resolved.Prioridades[clase] = prio
	}

	// Copy any other priorities defined in cfg.
	if cfg.Prioridades != nil {
		for k, v := range cfg.Prioridades {
			resolved.Prioridades[k] = v
		}
	}

	e := &Ejecutor{
		cfg:           resolved,
		semaforos:     make(map[Clase]*semaforo),
		procesosFondo: make(map[*Proceso]struct{}),
	}

	for clase, lim := range resolved.Limites {
		e.semaforos[clase] = nuevoSemaforo(lim)
	}

	return e
}

// Config returns the executor's active configuration.
func (e *Ejecutor) Config() Config {
	return e.cfg
}

// Limite returns the limit configured for a class.
func (e *Ejecutor) Limite(clase Clase) int {
	return e.cfg.Limites[clase]
}

// ReproduccionesActivas returns the current number of active playback processes.
func (e *Ejecutor) ReproduccionesActivas() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.reproduccionesActivas
}

// semaforoPara returns the semaphore associated with the class.
func (e *Ejecutor) semaforoPara(clase Clase) *semaforo {
	e.mu.RLock()
	sem, ok := e.semaforos[clase]
	e.mu.RUnlock()
	if ok {
		return sem
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	sem, ok = e.semaforos[clase]
	if !ok {
		lim := e.cfg.Limites[clase]
		if lim <= 0 {
			lim = 1
		}
		sem = nuevoSemaforo(lim)
		e.semaforos[clase] = sem
	}
	return sem
}

// Proceso represents a running process managed by Ejecutor.
type Proceso struct {
	ejecutor  *Ejecutor
	clase     Clase
	cmd       *exec.Cmd
	ctx       context.Context
	done      chan struct{}
	waitDone  chan struct{}
	stderrBuf *bufferCircular
	sem       *semaforo

	mu            sync.Mutex
	pausadoManual bool
	pausadoAuto   bool
	terminado     bool
	waitErr       error
}

// PID returns the main process identifier (PID) of the launched process.
func (p *Proceso) PID() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

// Pid is an alias of PID.
func (p *Proceso) Pid() int {
	return p.PID()
}

// Clase returns the class assigned to the process.
func (p *Proceso) Clase() Clase {
	if p == nil {
		return ""
	}
	return p.clase
}

// Pausar manually pauses the process by sending SIGSTOP to its group.
func (p *Proceso) Pausar() error {
	if p == nil || p.ejecutor == nil {
		return errors.New("process or executor not initialized")
	}
	return p.ejecutor.Pausar(p)
}

// Reanudar manually resumes the paused process by sending SIGCONT to its group.
func (p *Proceso) Reanudar() error {
	if p == nil || p.ejecutor == nil {
		return errors.New("process or executor not initialized")
	}
	return p.ejecutor.Reanudar(p)
}

// Pausado returns true if the process is currently paused, manually or automatically.
func (p *Proceso) Pausado() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pausadoManual || p.pausadoAuto
}

// PausadoManual returns true if the process was paused manually.
func (p *Proceso) PausadoManual() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pausadoManual
}

// PausadoAuto returns true if the process was paused automatically.
func (p *Proceso) PausadoAuto() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pausadoAuto
}

// Wait waits for the process to finish and returns the resulting error, or nil on success.
func (p *Proceso) Wait() error {
	if p == nil {
		return errors.New("process is nil")
	}
	<-p.waitDone
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.waitErr
}

func (p *Proceso) esperar() {
	waitErr := p.cmd.Wait()
	close(p.done)

	var retErr error
	if p.ctx.Err() != nil {
		retErr = fmt.Errorf("process canceled by context: %w", p.ctx.Err())
	} else if waitErr != nil {
		var exitErr *exec.ExitError
		codigo := -1
		if errors.As(waitErr, &exitErr) {
			codigo = exitErr.ExitCode()
		}
		retErr = &ErrorSalida{
			Codigo: codigo,
			Stderr: p.stderrBuf.Bytes(),
			Err:    waitErr,
		}
	}

	p.mu.Lock()
	p.terminado = true
	p.waitErr = retErr
	p.mu.Unlock()

	p.ejecutor.procesoTerminado(p)
	close(p.waitDone)
}

// Start starts a process in its own group with priority and limits according to its class,
// returning a *Proceso to control execution, pause and wait.
func (e *Ejecutor) Start(ctx context.Context, clase Clase, nombre string, args ...string) (*Proceso, error) {
	p, _, err := e.arrancar(ctx, clase, false, nombre, args...)
	return p, err
}

// StartSalida is like Start but also returns the process's standard output. The reader reaches EOF
// when the process ends; it must be consumed fully or the process blocks when the pipe fills up.
func (e *Ejecutor) StartSalida(ctx context.Context, clase Clase, nombre string, args ...string) (*Proceso, io.ReadCloser, error) {
	return e.arrancar(ctx, clase, true, nombre, args...)
}

func (e *Ejecutor) arrancar(ctx context.Context, clase Clase, conSalida bool, nombre string, args ...string) (*Proceso, io.ReadCloser, error) {
	sem := e.semaforoPara(clase)
	if err := sem.Adquirir(ctx); err != nil {
		return nil, nil, fmt.Errorf("acquiring slot for class %s: %w", clase, err)
	}

	if err := ctx.Err(); err != nil {
		sem.Liberar()
		return nil, nil, fmt.Errorf("context canceled before starting process: %w", err)
	}

	cmd := exec.Command(nombre, args...)
	prepararCmd(cmd)

	stderrBuf := nuevoBufferCircular(LimiteStderr)
	var lector, escritor *os.File
	if conSalida {
		r, w, err := os.Pipe()
		if err != nil {
			sem.Liberar()
			return nil, nil, fmt.Errorf("creating output pipe: %w", err)
		}
		lector, escritor = r, w
		cmd.Stdout = w
	}
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		cerrarTuberia(lector, escritor)
		sem.Liberar()
		return nil, nil, fmt.Errorf("starting process %s: %w", nombre, err)
	}

	if escritor != nil {
		_ = escritor.Close() // the child keeps its copy; the reader sees EOF when it ends
	}
	prio := e.cfg.Prioridades[clase]
	if err := aplicarPrioridad(cmd.Process.Pid, prio); err != nil {
		_ = matarGrupo(cmd)
		_ = cmd.Wait()
		sem.Liberar()
		cerrarTuberia(lector, nil)
		return nil, nil, fmt.Errorf("applying priority for class %s: %w", clase, err)
	}

	p := &Proceso{
		ejecutor:  e,
		clase:     clase,
		cmd:       cmd,
		ctx:       ctx,
		done:      make(chan struct{}),
		waitDone:  make(chan struct{}),
		stderrBuf: stderrBuf,
		sem:       sem,
	}

	// Register the process and apply the automatic pause rules for background work.
	e.mu.Lock()
	if clase == Reproduccion {
		e.reproduccionesActivas++
		if e.reproduccionesActivas == 1 {
			for fondoProc := range e.procesosFondo {
				fondoProc.mu.Lock()
				fondoProc.pausadoAuto = true
				if !fondoProc.pausadoManual && !fondoProc.terminado {
					_ = pausarGrupo(fondoProc.PID())
				}
				fondoProc.mu.Unlock()
			}
		}
	} else if clase == Fondo {
		e.procesosFondo[p] = struct{}{}
		if e.reproduccionesActivas > 0 {
			p.pausadoAuto = true
			_ = pausarGrupo(p.PID())
		}
	}
	e.mu.Unlock()

	go func() {
		select {
		case <-ctx.Done():
			_ = matarGrupo(cmd)
		case <-p.done:
		}
	}()

	go p.esperar()

	if lector == nil {
		return p, nil, nil
	}
	return p, lector, nil
}

func (e *Ejecutor) procesoTerminado(p *Proceso) {
	p.sem.Liberar()

	e.mu.Lock()
	defer e.mu.Unlock()

	if p.clase == Reproduccion {
		e.reproduccionesActivas--
		if e.reproduccionesActivas == 0 {
			for fondoProc := range e.procesosFondo {
				fondoProc.mu.Lock()
				fondoProc.pausadoAuto = false
				if !fondoProc.pausadoManual && !fondoProc.terminado {
					_ = reanudarGrupo(fondoProc.PID())
				}
				fondoProc.mu.Unlock()
			}
		}
	} else if p.clase == Fondo {
		delete(e.procesosFondo, p)
	}
}

// Pausar sends SIGSTOP to the process group and records the manual pause.
func (e *Ejecutor) Pausar(p *Proceso) error {
	if p == nil {
		return errors.New("process is nil")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.terminado {
		return errors.New("the process has already finished")
	}
	if p.pausadoManual {
		return nil
	}
	p.pausadoManual = true

	if !p.pausadoAuto {
		if err := pausarGrupo(p.PID()); err != nil {
			return fmt.Errorf("pausing process %d: %w", p.PID(), err)
		}
	}
	return nil
}

// Reanudar resumes a manually paused process with SIGCONT.
func (e *Ejecutor) Reanudar(p *Proceso) error {
	if p == nil {
		return errors.New("process is nil")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.terminado {
		return errors.New("the process has already finished")
	}
	if !p.pausadoManual {
		return nil
	}
	p.pausadoManual = false

	if !p.pausadoAuto {
		if err := reanudarGrupo(p.PID()); err != nil {
			return fmt.Errorf("resuming process %d: %w", p.PID(), err)
		}
	}
	return nil
}

// Run runs a process in its own group, applying priorities and the class semaphore,
// canceling the whole group if the context ends and capturing bounded stderr on error.
func (e *Ejecutor) Run(ctx context.Context, clase Clase, nombre string, args ...string) error {
	p, err := e.Start(ctx, clase, nombre, args...)
	if err != nil {
		return err
	}
	return p.Wait()
}

func cerrarTuberia(r, w *os.File) {
	if r != nil {
		_ = r.Close()
	}
	if w != nil {
		_ = w.Close()
	}
}
