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

// Clase define la categoría de prioridad y concurrencia de un proceso.
type Clase string

const (
	Reproduccion Clase = "reproduccion"
	Fondo        Clase = "fondo"
)

// String devuelve la representación en cadena de la clase.
func (c Clase) String() string {
	return string(c)
}

// Prioridad define los valores de nice y ionice para una clase de proceso.
type Prioridad struct {
	Nice   int
	IOPrio int
}

// Constantes para clases de ionice en Linux.
const (
	IOPrioClassNone = 0
	IOPrioClassRT   = 1
	IOPrioClassBE   = 2
	IOPrioClassIdle = 3
)

// IOPrioValor construye el valor entero de ionice a partir de la clase y el dato (0-7).
func IOPrioValor(clase, dato int) int {
	return (clase << 13) | (dato & 0x1fff)
}

// Config define los límites de concurrencia y las prioridades por clase.
type Config struct {
	Limites     map[Clase]int
	Prioridades map[Clase]Prioridad
}

// DefaultConfig devuelve la configuración por defecto (arquitectura §8):
// Reproducción: límite 4, nice 0, ionice best-effort 0.
// Fondo: límite 1, nice 10, ionice best-effort 7.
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

// LimiteStderr es el tamaño máximo en bytes del buffer circular para capturar stderr.
const LimiteStderr = 8192

// ErrorSalida representa el fallo de un proceso cuando su código de salida es distinto de cero.
type ErrorSalida struct {
	Codigo int
	Stderr []byte
	Err    error
}

func (e *ErrorSalida) Error() string {
	if len(e.Stderr) > 0 {
		return fmt.Sprintf("el proceso terminó con código %d: %s", e.Codigo, string(e.Stderr))
	}
	return fmt.Sprintf("el proceso terminó con código %d", e.Codigo)
}

func (e *ErrorSalida) Unwrap() error {
	return e.Err
}

// bufferCircular almacena en un buffer circular acotado los últimos bytes escritos.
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

// semaforo implementa un semáforo contador mediante un canal con buffer.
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

// Ejecutor gestiona la ejecución de procesos por clases con semáforos y prioridades.
type Ejecutor struct {
	cfg                   Config
	mu                    sync.RWMutex
	semaforos             map[Clase]*semaforo
	reproduccionesActivas int
	procesosFondo         map[*Proceso]struct{}
}

// New crea un nuevo Ejecutor aplicando la configuración dada o los valores por defecto.
func New(cfg Config) *Ejecutor {
	def := DefaultConfig()

	resolved := Config{
		Limites:     make(map[Clase]int),
		Prioridades: make(map[Clase]Prioridad),
	}

	// Aplicar límites por defecto para clases conocidas si no se especifican
	for _, clase := range []Clase{Reproduccion, Fondo} {
		lim := def.Limites[clase]
		if cfg.Limites != nil && cfg.Limites[clase] > 0 {
			lim = cfg.Limites[clase]
		}
		resolved.Limites[clase] = lim
	}

	// Copiar otros límites definidos en cfg
	if cfg.Limites != nil {
		for k, v := range cfg.Limites {
			if v > 0 {
				resolved.Limites[k] = v
			}
		}
	}

	// Aplicar prioridades por defecto para clases conocidas si no se especifican
	for _, clase := range []Clase{Reproduccion, Fondo} {
		prio := def.Prioridades[clase]
		if cfg.Prioridades != nil {
			if p, ok := cfg.Prioridades[clase]; ok {
				prio = p
			}
		}
		resolved.Prioridades[clase] = prio
	}

	// Copiar otras prioridades definidas en cfg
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

// Config devuelve la configuración activa del ejecutor.
func (e *Ejecutor) Config() Config {
	return e.cfg
}

// Limite devuelve el límite configurado para una clase.
func (e *Ejecutor) Limite(clase Clase) int {
	return e.cfg.Limites[clase]
}

// ReproduccionesActivas devuelve la cantidad actual de procesos de reproducción activos.
func (e *Ejecutor) ReproduccionesActivas() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.reproduccionesActivas
}

// semaforoPara devuelve el semáforo asociado a la clase.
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

// Proceso representa un proceso en ejecución gestionado por Ejecutor.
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

// PID devuelve el identificador de proceso principal (PID) del proceso lanzado.
func (p *Proceso) PID() int {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return 0
	}
	return p.cmd.Process.Pid
}

// Pid es un alias de PID para compatibilidad de nomenclatura.
func (p *Proceso) Pid() int {
	return p.PID()
}

// Clase devuelve la clase asignada al proceso.
func (p *Proceso) Clase() Clase {
	if p == nil {
		return ""
	}
	return p.clase
}

// Pausar pausa manualmente el proceso enviando SIGSTOP a su grupo.
func (p *Proceso) Pausar() error {
	if p == nil || p.ejecutor == nil {
		return errors.New("proceso o ejecutor no inicializado")
	}
	return p.ejecutor.Pausar(p)
}

// Reanudar reanuda manualmente el proceso pausado enviando SIGCONT a su grupo.
func (p *Proceso) Reanudar() error {
	if p == nil || p.ejecutor == nil {
		return errors.New("proceso o ejecutor no inicializado")
	}
	return p.ejecutor.Reanudar(p)
}

// Pausado devuelve true si el proceso está actualmente pausado manual o automáticamente.
func (p *Proceso) Pausado() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pausadoManual || p.pausadoAuto
}

// PausadoManual devuelve true si el proceso fue pausado manualmente.
func (p *Proceso) PausadoManual() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pausadoManual
}

// PausadoAuto devuelve true si el proceso fue pausado automáticamente.
func (p *Proceso) PausadoAuto() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.pausadoAuto
}

// Wait espera la finalización del proceso y devuelve el error resultante o nil si tuvo éxito.
func (p *Proceso) Wait() error {
	if p == nil {
		return errors.New("proceso es nil")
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
		retErr = fmt.Errorf("proceso cancelado por contexto: %w", p.ctx.Err())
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

// Start inicia un proceso en su propio grupo con prioridad y límites según su clase,
// devolviendo un *Proceso para control de ejecución, pausa y espera.
func (e *Ejecutor) Start(ctx context.Context, clase Clase, nombre string, args ...string) (*Proceso, error) {
	p, _, err := e.arrancar(ctx, clase, false, nombre, args...)
	return p, err
}

// StartSalida es como Start pero además devuelve la salida estándar del proceso. El lector llega a EOF
// cuando el proceso termina; hay que consumirlo entero o el proceso se bloquea al llenarse la tubería.
func (e *Ejecutor) StartSalida(ctx context.Context, clase Clase, nombre string, args ...string) (*Proceso, io.ReadCloser, error) {
	return e.arrancar(ctx, clase, true, nombre, args...)
}

func (e *Ejecutor) arrancar(ctx context.Context, clase Clase, conSalida bool, nombre string, args ...string) (*Proceso, io.ReadCloser, error) {
	sem := e.semaforoPara(clase)
	if err := sem.Adquirir(ctx); err != nil {
		return nil, nil, fmt.Errorf("adquiriendo cupo para clase %s: %w", clase, err)
	}

	if err := ctx.Err(); err != nil {
		sem.Liberar()
		return nil, nil, fmt.Errorf("contexto cancelado antes de iniciar proceso: %w", err)
	}

	cmd := exec.Command(nombre, args...)
	prepararCmd(cmd)

	stderrBuf := nuevoBufferCircular(LimiteStderr)
	var lector, escritor *os.File
	if conSalida {
		r, w, err := os.Pipe()
		if err != nil {
			sem.Liberar()
			return nil, nil, fmt.Errorf("creando tubería de salida: %w", err)
		}
		lector, escritor = r, w
		cmd.Stdout = w
	}
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		cerrarTuberia(lector, escritor)
		sem.Liberar()
		return nil, nil, fmt.Errorf("iniciando proceso %s: %w", nombre, err)
	}

	if escritor != nil {
		_ = escritor.Close() // el hijo conserva su copia; el lector ve EOF al terminar
	}
	prio := e.cfg.Prioridades[clase]
	if err := aplicarPrioridad(cmd.Process.Pid, prio); err != nil {
		_ = matarGrupo(cmd)
		_ = cmd.Wait()
		sem.Liberar()
		cerrarTuberia(lector, nil)
		return nil, nil, fmt.Errorf("aplicando prioridad para clase %s: %w", clase, err)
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

	// Registrar proceso y aplicar reglas de pausa automática del fondo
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

	// Goroutine para monitorear cancelación por contexto
	go func() {
		select {
		case <-ctx.Done():
			_ = matarGrupo(cmd)
		case <-p.done:
		}
	}()

	// Goroutine para esperar la terminación del proceso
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

// Pausar envía SIGSTOP al grupo del proceso y registra la pausa manual.
func (e *Ejecutor) Pausar(p *Proceso) error {
	if p == nil {
		return errors.New("proceso es nil")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.terminado {
		return errors.New("el proceso ya ha terminado")
	}
	if p.pausadoManual {
		return nil
	}
	p.pausadoManual = true

	if !p.pausadoAuto {
		if err := pausarGrupo(p.PID()); err != nil {
			return fmt.Errorf("pausando proceso %d: %w", p.PID(), err)
		}
	}
	return nil
}

// Reanudar reanuda un proceso previamente pausado manualmente con SIGCONT.
func (e *Ejecutor) Reanudar(p *Proceso) error {
	if p == nil {
		return errors.New("proceso es nil")
	}
	e.mu.Lock()
	defer e.mu.Unlock()

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.terminado {
		return errors.New("el proceso ya ha terminado")
	}
	if !p.pausadoManual {
		return nil
	}
	p.pausadoManual = false

	if !p.pausadoAuto {
		if err := reanudarGrupo(p.PID()); err != nil {
			return fmt.Errorf("reanudando proceso %d: %w", p.PID(), err)
		}
	}
	return nil
}

// Run ejecuta un proceso en su propio grupo, aplicando prioridades y semáforo de clase,
// cancelando todo el grupo si el contexto finaliza y capturando stderr acotado en caso de error.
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
