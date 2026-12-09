package ffrun

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

const envHelper = "MAKU_FFRUN_HELPER"

func TestMain(m *testing.M) {
	if os.Getenv(envHelper) == "1" {
		ejecutarHelper()
		return
	}
	os.Exit(m.Run())
}

// ejecutarHelper implements the subprocess used to test limits, priorities,
// group cancellation and stderr capture.
func ejecutarHelper() {
	if len(os.Args) < 3 || os.Args[1] != "helper" {
		os.Exit(0)
	}

	modo := os.Args[2]
	switch modo {
	case "concurrencia":
		addr := os.Args[3]
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			os.Exit(1)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "%d\n", os.Getpid())
		buf := make([]byte, 1)
		_, _ = conn.Read(buf)
		os.Exit(0)

	case "con-hijo":
		addr := os.Args[3]
		hijo := exec.Command(os.Args[0], "helper", "dormir-largo")
		hijo.Env = append(os.Environ(), envHelper+"=1")
		if err := hijo.Start(); err != nil {
			os.Exit(2)
		}
		conn, err := net.Dial("tcp", addr)
		if err != nil {
			_ = hijo.Process.Kill()
			os.Exit(3)
		}
		defer conn.Close()
		fmt.Fprintf(conn, "%d\n", os.Getpid())
		_ = hijo.Wait()
		os.Exit(0)

	case "dormir-largo":
		time.Sleep(30 * time.Second)
		os.Exit(0)

	case "dormir":
		dur, _ := time.ParseDuration(os.Args[3])
		time.Sleep(dur)
		os.Exit(0)

	case "bandera":
		ruta := os.Args[3]
		_ = os.WriteFile(ruta, []byte("ok"), 0o644)
		os.Exit(0)

	case "contador":
		ruta := os.Args[3]
		limite := 0
		if len(os.Args) > 4 {
			limite, _ = strconv.Atoi(os.Args[4])
		}
		tmpRuta := ruta + ".tmp"
		c := 0
		for {
			c++
			_ = os.WriteFile(tmpRuta, []byte(strconv.Itoa(c)), 0o644)
			_ = os.Rename(tmpRuta, ruta)
			if limite > 0 && c >= limite {
				os.Exit(0)
			}
			time.Sleep(20 * time.Millisecond)
		}

	case "stderr":
		tam, _ := strconv.Atoi(os.Args[3])
		codigo, _ := strconv.Atoi(os.Args[4])
		var datos []byte
		if tam == 100 {
			datos = make([]byte, tam)
			for i := range datos {
				datos[i] = byte('A' + (i % 26))
			}
		} else {
			datos = make([]byte, tam)
			for i := range datos {
				datos[i] = byte(i % 256)
			}
		}
		_, _ = os.Stderr.Write(datos)
		os.Exit(codigo)

	default:
		os.Exit(0)
	}
}

func binarioTest(t *testing.T) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	return exe
}

type coordinador struct {
	ln         net.Listener
	mu         sync.Mutex
	activos    int
	maximos    int
	conexiones []net.Conn
	pids       []int
	notificar  chan struct{}
}

func nuevoCoordinador(t *testing.T) *coordinador {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("iniciando coordinador: %v", err)
	}
	c := &coordinador{
		ln:        ln,
		notificar: make(chan struct{}, 100),
	}
	t.Cleanup(func() {
		_ = ln.Close()
		c.mu.Lock()
		for _, conn := range c.conexiones {
			_ = conn.Close()
		}
		c.mu.Unlock()
	})
	go c.bucleAceptar()
	return c
}

func (c *coordinador) bucleAceptar() {
	for {
		conn, err := c.ln.Accept()
		if err != nil {
			return
		}
		go c.manejarConn(conn)
	}
}

func (c *coordinador) manejarConn(conn net.Conn) {
	c.mu.Lock()
	c.activos++
	if c.activos > c.maximos {
		c.maximos = c.activos
	}
	c.conexiones = append(c.conexiones, conn)
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		c.activos--
		c.mu.Unlock()
		_ = conn.Close()
		select {
		case c.notificar <- struct{}{}:
		default:
		}
	}()

	var pid int
	_, _ = fmt.Fscanf(conn, "%d\n", &pid)
	if pid > 0 {
		c.mu.Lock()
		c.pids = append(c.pids, pid)
		c.mu.Unlock()
	}

	select {
	case c.notificar <- struct{}{}:
	default:
	}

	buf := make([]byte, 1)
	_, _ = conn.Read(buf)
}

func (c *coordinador) esperarActivos(t *testing.T, n int, timeout time.Duration) {
	t.Helper()
	tope := time.After(timeout)
	for {
		c.mu.Lock()
		activos := c.activos
		c.mu.Unlock()
		if activos >= n {
			return
		}
		select {
		case <-c.notificar:
		case <-tope:
			t.Fatalf("timed out waiting for %d active, have %d", n, activos)
		}
	}
}

func (c *coordinador) esperarPids(t *testing.T, n int, timeout time.Duration) {
	t.Helper()
	tope := time.After(timeout)
	for {
		c.mu.Lock()
		tot := len(c.pids)
		c.mu.Unlock()
		if tot >= n {
			return
		}
		select {
		case <-c.notificar:
		case <-tope:
			t.Fatalf("tiempo agotado esperando %d pids, hay %d", n, tot)
		}
	}
}

func (c *coordinador) liberarUno() {
	c.mu.Lock()
	var conn net.Conn
	if len(c.conexiones) > 0 {
		conn = c.conexiones[0]
		c.conexiones = c.conexiones[1:]
	}
	c.mu.Unlock()
	if conn != nil {
		_, _ = conn.Write([]byte{1})
	}
}

func (c *coordinador) liberarTodos() {
	c.mu.Lock()
	conns := c.conexiones
	c.conexiones = nil
	c.mu.Unlock()
	for _, conn := range conns {
		_, _ = conn.Write([]byte{1})
	}
}

func leerNiceProcStat(pid int) (int, error) {
	datos, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, fmt.Errorf("leyendo /proc/%d/stat: %w", pid, err)
	}
	str := string(datos)
	idx := strings.LastIndex(str, ")")
	if idx == -1 {
		return 0, fmt.Errorf("unrecognized format in /proc/%d/stat: %s", pid, str)
	}
	campos := strings.Fields(str[idx+1:])
	// campos[0] is state (field 3)
	// campos[16] is nice (field 19)
	if len(campos) < 17 {
		return 0, fmt.Errorf("campos insuficientes en /proc/%d/stat: %d", pid, len(campos))
	}
	return strconv.Atoi(campos[16])
}

func leerEstadoProcStat(pid int) (string, error) {
	datos, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", fmt.Errorf("leyendo /proc/%d/stat: %w", pid, err)
	}
	str := string(datos)
	idx := strings.LastIndex(str, ")")
	if idx == -1 {
		return "", fmt.Errorf("unrecognized format in /proc/%d/stat: %s", pid, str)
	}
	campos := strings.Fields(str[idx+1:])
	if len(campos) < 1 {
		return "", fmt.Errorf("campos insuficientes en /proc/%d/stat: %d", pid, len(campos))
	}
	return campos[0], nil
}

func leerContador(ruta string) int {
	datos, err := os.ReadFile(ruta)
	if err != nil || len(datos) == 0 {
		return -1
	}
	val, err := strconv.Atoi(strings.TrimSpace(string(datos)))
	if err != nil {
		return -1
	}
	return val
}

func esperarEstado(t *testing.T, pid int, esperado string, timeout time.Duration) {
	t.Helper()
	tope := time.Now().Add(timeout)
	for {
		st, err := leerEstadoProcStat(pid)
		if err == nil && st == esperado {
			return
		}
		if time.Now().After(tope) {
			t.Fatalf("timed out waiting for state %s for pid %d (current: %s, err: %v)", esperado, pid, st, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func esperarNoEstado(t *testing.T, pid int, noEsperado string, timeout time.Duration) {
	t.Helper()
	tope := time.Now().Add(timeout)
	for {
		st, err := leerEstadoProcStat(pid)
		if err == nil && st != noEsperado {
			return
		}
		if time.Now().After(tope) {
			t.Fatalf("timed out waiting for pid %d to leave state %s (current: %s, err: %v)", pid, noEsperado, st, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Limit 2 with 5 processes.
func TestLimite2Con5Procesos(t *testing.T) {
	t.Setenv(envHelper, "1")
	coord := nuevoCoordinador(t)

	cfg := DefaultConfig()
	cfg.Limites[Reproduccion] = 2
	e := New(cfg)

	ctx := context.Background()
	bin := binarioTest(t)

	var wg sync.WaitGroup
	errCh := make(chan error, 5)

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := e.Run(ctx, Reproduccion, bin, "helper", "concurrencia", coord.ln.Addr().String())
			if err != nil {
				errCh <- err
			}
		}()
	}

	for i := 0; i < 5; i++ {
		coord.esperarPids(t, i+1, 3*time.Second)
		coord.mu.Lock()
		if coord.activos > 2 || coord.maximos > 2 {
			t.Fatalf("active maximum exceeded 2: activos=%d, maximos=%d", coord.activos, coord.maximos)
		}
		coord.mu.Unlock()
		coord.liberarUno()
	}

	wg.Wait()
	close(errCh)

	for err := range errCh {
		t.Errorf("error inesperado en Run: %v", err)
	}

	coord.mu.Lock()
	finalMax := coord.maximos
	total := len(coord.pids)
	coord.mu.Unlock()

	if finalMax > 2 {
		t.Errorf("maximum simultaneous live processes was %d (expected <= 2)", finalMax)
	}
	if total != 5 {
		t.Errorf("total processes run: %d (expected 5)", total)
	}
}

// Default values 4/1.
func TestValoresPorDefecto(t *testing.T) {
	def := DefaultConfig()
	if def.Limites[Reproduccion] != 4 {
		t.Errorf("default limit Reproduccion = %d (expected 4)", def.Limites[Reproduccion])
	}
	if def.Limites[Fondo] != 1 {
		t.Errorf("default limit Fondo = %d (expected 1)", def.Limites[Fondo])
	}

	e := New(Config{})
	if e.Limite(Reproduccion) != 4 {
		t.Errorf("e.Limite(Reproduccion) = %d (expected 4)", e.Limite(Reproduccion))
	}
	if e.Limite(Fondo) != 1 {
		t.Errorf("e.Limite(Fondo) = %d (expected 1)", e.Limite(Fondo))
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	ctx := context.Background()

	// 5 playback processes with defaults (at most 4 may run simultaneously)
	coordRep := nuevoCoordinador(t)
	var wgRep sync.WaitGroup
	for i := 0; i < 5; i++ {
		wgRep.Add(1)
		go func() {
			defer wgRep.Done()
			_ = e.Run(ctx, Reproduccion, bin, "helper", "concurrencia", coordRep.ln.Addr().String())
		}()
	}
	coordRep.esperarActivos(t, 4, 3*time.Second)
	coordRep.mu.Lock()
	maxRep := coordRep.maximos
	coordRep.mu.Unlock()
	if maxRep > 4 {
		t.Errorf("playback exceeded limit 4: %d", maxRep)
	}
	for i := 0; i < 5; i++ {
		coordRep.esperarPids(t, i+1, 3*time.Second)
		coordRep.liberarUno()
	}
	wgRep.Wait()

	// 2 background processes with defaults (at most 1 may run at a time)
	coordFondo := nuevoCoordinador(t)
	var wgFondo sync.WaitGroup
	for i := 0; i < 2; i++ {
		wgFondo.Add(1)
		go func() {
			defer wgFondo.Done()
			_ = e.Run(ctx, Fondo, bin, "helper", "concurrencia", coordFondo.ln.Addr().String())
		}()
	}
	coordFondo.esperarActivos(t, 1, 3*time.Second)
	time.Sleep(30 * time.Millisecond)
	coordFondo.mu.Lock()
	maxFondo := coordFondo.maximos
	coordFondo.mu.Unlock()
	if maxFondo > 1 {
		t.Errorf("background exceeded limit 1: %d", maxFondo)
	}
	for i := 0; i < 2; i++ {
		coordFondo.esperarPids(t, i+1, 3*time.Second)
		coordFondo.liberarUno()
	}
	wgFondo.Wait()
}

// Playback starts in under 200 ms with the background class full.
func TestReproduccionArrancaRapidoConFondoLleno(t *testing.T) {
	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	coordFondo := nuevoCoordinador(t)
	coordRep := nuevoCoordinador(t)

	cfg := DefaultConfig()
	cfg.Limites[Fondo] = 1
	e := New(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Fill the background class
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx, Fondo, bin, "helper", "concurrencia", coordFondo.ln.Addr().String())
	}()

	coordFondo.esperarActivos(t, 1, 3*time.Second)

	// 2. Measure playback start time
	inicio := time.Now()
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx, Reproduccion, bin, "helper", "concurrencia", coordRep.ln.Addr().String())
	}()

	coordRep.esperarActivos(t, 1, 200*time.Millisecond)
	duracion := time.Since(inicio)

	if duracion >= 200*time.Millisecond {
		t.Fatalf("playback took %v (expected < 200ms)", duracion)
	}

	coordRep.liberarTodos()
	coordFondo.liberarTodos()
	wg.Wait()
}

// On Linux, compare field 19 of /proc/<pid>/stat and the ioprio_get value.
func TestPrioridadLinuxStatEIOPrio(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux only")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	coord := nuevoCoordinador(t)

	cfg := DefaultConfig()
	cfg.Prioridades[Reproduccion] = Prioridad{Nice: 0, IOPrio: IOPrioValor(IOPrioClassBE, 0)}
	cfg.Prioridades[Fondo] = Prioridad{Nice: 10, IOPrio: IOPrioValor(IOPrioClassBE, 7)}
	e := New(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Fondo class
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx, Fondo, bin, "helper", "concurrencia", coord.ln.Addr().String())
	}()

	coord.esperarActivos(t, 1, 3*time.Second)

	coord.mu.Lock()
	pidFondo := coord.pids[len(coord.pids)-1]
	coord.mu.Unlock()

	niceFondo, err := leerNiceProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error reading background stat (%d): %v", pidFondo, err)
	}
	if niceFondo != 10 {
		t.Errorf("background nice in field 19 de /proc/%d/stat = %d (expected 10)", pidFondo, niceFondo)
	}

	ioprioFondo, err := ObtenerIOPrio(pidFondo)
	if err != nil {
		t.Fatalf("ioprio_get error for background (%d): %v", pidFondo, err)
	}
	esperadoFondo := IOPrioValor(IOPrioClassBE, 7)
	if ioprioFondo != esperadoFondo {
		t.Errorf("ioprio_get background = %d (expected %d)", ioprioFondo, esperadoFondo)
	}

	coord.liberarTodos()
	wg.Wait()

	// Reproduccion class
	coordRep := nuevoCoordinador(t)
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx, Reproduccion, bin, "helper", "concurrencia", coordRep.ln.Addr().String())
	}()

	coordRep.esperarActivos(t, 1, 3*time.Second)

	coordRep.mu.Lock()
	pidRep := coordRep.pids[len(coordRep.pids)-1]
	coordRep.mu.Unlock()

	niceRep, err := leerNiceProcStat(pidRep)
	if err != nil {
		t.Fatalf("error reading playback stat (%d): %v", pidRep, err)
	}
	if niceRep != 0 {
		t.Errorf("playback nice in field 19 of /proc/%d/stat = %d (expected 0)", pidRep, niceRep)
	}

	ioprioRep, err := ObtenerIOPrio(pidRep)
	if err != nil {
		t.Fatalf("ioprio_get error for playback (%d): %v", pidRep, err)
	}
	esperadoRep := IOPrioValor(IOPrioClassBE, 0)
	if ioprioRep != esperadoRep {
		t.Errorf("ioprio_get playback = %d (expected %d)", ioprioRep, esperadoRep)
	}

	coordRep.liberarTodos()
	wg.Wait()
}

// On non-Linux, nice/ionice do not return an error.
func TestNoLinuxSinErrorNiceIonice(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("non-Linux behavior test")
	}
	err := aplicarPrioridad(os.Getpid(), Prioridad{Nice: 10, IOPrio: 16391})
	if err != nil {
		t.Errorf("aplicarPrioridad on non-Linux returned an unexpected error: %v", err)
	}
}

// After pausing, the state is 'T' and the helper's counter does not advance in 500 ms;
// after resuming, the counter advances and the error is nil.
func TestPausaManualContadorHelper(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux only")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ruta := filepath.Join(t.TempDir(), "contador.txt")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	p, err := e.Start(ctx, Reproduccion, bin, "helper", "contador", ruta, "50")
	if err != nil {
		t.Fatalf("error en Start: %v", err)
	}
	defer func() {
		cancel()
		_ = p.Wait()
	}()

	pid := p.PID()
	if pid <= 0 {
		t.Fatalf("invalid PID: %d", pid)
	}

	// Wait for it to start counting (at least c >= 2)
	tope := time.Now().Add(3 * time.Second)
	for {
		c := leerContador(ruta)
		if c >= 2 {
			break
		}
		if time.Now().After(tope) {
			t.Fatalf("timeout waiting for the counter to start, current value: %d", c)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Pause the process manually
	if err := p.Pausar(); err != nil {
		t.Fatalf("error pausing: %v", err)
	}

	// Check the state becomes 'T'
	esperarEstado(t, pid, "T", 1*time.Second)

	// Check the counter does not advance in 500 ms
	c1 := leerContador(ruta)
	time.Sleep(500 * time.Millisecond)
	c2 := leerContador(ruta)
	if c1 != c2 {
		t.Fatalf("the counter advanced during the pause: before=%d, after=%d", c1, c2)
	}

	// Resume the process
	if err := p.Reanudar(); err != nil {
		t.Fatalf("error resuming: %v", err)
	}

	// Check the counter advances
	tope = time.Now().Add(3 * time.Second)
	for {
		c3 := leerContador(ruta)
		if c3 > c2 {
			break
		}
		if time.Now().After(tope) {
			t.Fatalf("the counter did not advance after resuming: c2=%d, c3=%d", c2, c3)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Wait for the process to finish with exit 0 (nil error)
	waitErr := p.Wait()
	if waitErr != nil {
		t.Fatalf("expected nil error after the counter finished, got: %v", waitErr)
	}
}

// The background process goes to 'T' within 200 ms when a playback starts and only resumes once the second playback ends.
func TestPausaAutomaticaFondoConReproducciones(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux only")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ctxFondo, cancelFondo := context.WithCancel(context.Background())
	defer cancelFondo()

	// 1. Start background
	pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting background: %v", err)
	}
	defer func() {
		cancelFondo()
		_ = pFondo.Wait()
	}()

	pidFondo := pFondo.PID()
	esperarNoEstado(t, pidFondo, "T", 1*time.Second)

	// 2. Start the first playback and measure time to 'T'
	ctxRep1, cancelRep1 := context.WithCancel(context.Background())
	inicio := time.Now()
	pRep1, err := e.Start(ctxRep1, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting playback 1: %v", err)
	}
	defer func() {
		cancelRep1()
		_ = pRep1.Wait()
	}()

	esperarEstado(t, pidFondo, "T", 200*time.Millisecond)
	duracion := time.Since(inicio)
	if duracion > 200*time.Millisecond {
		t.Fatalf("background took %v to reach 'T' (expected <= 200ms)", duracion)
	}

	// 3. Start the second playback
	ctxRep2, cancelRep2 := context.WithCancel(context.Background())
	pRep2, err := e.Start(ctxRep2, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting playback 2: %v", err)
	}
	defer func() {
		cancelRep2()
		_ = pRep2.Wait()
	}()

	// 4. End the first playback
	cancelRep1()
	_ = pRep1.Wait()

	// 5. Check the background stays in 'T' (it only resumes when the second ends)
	time.Sleep(100 * time.Millisecond)
	st, err := leerEstadoProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error reading background state: %v", err)
	}
	if st != "T" {
		t.Fatalf("background resumed before the second playback ended (state: %s)", st)
	}

	// 6. End the second playback
	cancelRep2()
	_ = pRep2.Wait()

	// 7. Check the background resumes (leaves 'T')
	esperarNoEstado(t, pidFondo, "T", 1*time.Second)
}

// A background process started while a playback is active ends up paused.
func TestFondoLanzadoConReproduccionNacePausado(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux only")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ctxRep, cancelRep := context.WithCancel(context.Background())
	defer cancelRep()

	pRep, err := e.Start(ctxRep, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting playback: %v", err)
	}
	defer func() {
		cancelRep()
		_ = pRep.Wait()
	}()

	esperarNoEstado(t, pRep.PID(), "T", 1*time.Second)

	// Start background with a playback active
	ctxFondo, cancelFondo := context.WithCancel(context.Background())
	defer cancelFondo()

	pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting background: %v", err)
	}
	defer func() {
		cancelFondo()
		_ = pFondo.Wait()
	}()

	pidFondo := pFondo.PID()
	// Check it is paused in 'T'
	esperarEstado(t, pidFondo, "T", 200*time.Millisecond)

	time.Sleep(100 * time.Millisecond)
	st, err := leerEstadoProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error reading background state: %v", err)
	}
	if st != "T" {
		t.Fatalf("expected state 'T' for a background process born with an active playback, current: %s", st)
	}

	// It must resume when the playback ends
	cancelRep()
	_ = pRep.Wait()

	esperarNoEstado(t, pidFondo, "T", 1*time.Second)
}

// A manual pause stays in 'T' 500 ms after the last playback ends.
func TestPausaManualPrevaleceTrasTerminarReproduccion(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux only")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ctxFondo, cancelFondo := context.WithCancel(context.Background())
	defer cancelFondo()

	pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting background: %v", err)
	}
	defer func() {
		cancelFondo()
		_ = pFondo.Wait()
	}()

	pidFondo := pFondo.PID()
	esperarNoEstado(t, pidFondo, "T", 1*time.Second)

	// Start playback
	ctxRep, cancelRep := context.WithCancel(context.Background())
	pRep, err := e.Start(ctxRep, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error starting playback: %v", err)
	}
	defer func() {
		cancelRep()
		_ = pRep.Wait()
	}()

	// Background goes to 'T' automatically
	esperarEstado(t, pidFondo, "T", 200*time.Millisecond)

	// Pause background manually (the manual pause must prevail)
	if err := pFondo.Pausar(); err != nil {
		t.Fatalf("error pausing background manually: %v", err)
	}

	// End the last playback
	cancelRep()
	_ = pRep.Wait()

	// Check it is still in 'T' after 500 ms
	time.Sleep(500 * time.Millisecond)
	st, err := leerEstadoProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error reading background state: %v", err)
	}
	if st != "T" {
		t.Fatalf("500 ms after playback ended, background is not in 'T': %s", st)
	}

	// Resume manually
	if err := pFondo.Reanudar(); err != nil {
		t.Fatalf("error resuming background: %v", err)
	}

	esperarNoEstado(t, pidFondo, "T", 1*time.Second)
}

// Canceling a process with a child returns within 2 s, errors.Is(err, context.Canceled) holds and kill(-pgid,0) returns ESRCH.
func TestCancelarProcesoConHijo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux (process groups and kill(-pgid, 0))")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	coord := nuevoCoordinador(t)
	e := New(DefaultConfig())

	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- e.Run(ctx, Reproduccion, bin, "helper", "con-hijo", coord.ln.Addr().String())
	}()

	coord.esperarActivos(t, 1, 3*time.Second)

	coord.mu.Lock()
	pgid := coord.pids[0]
	coord.mu.Unlock()

	// Check the group is alive before canceling
	if err := syscall.Kill(-pgid, 0); err != nil {
		t.Fatalf("group %d does not respond to signal 0: %v", pgid, err)
	}

	inicio := time.Now()
	cancel()

	var err error
	select {
	case err = <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("Run took more than 2 seconds to return after canceling")
	}
	duracion := time.Since(inicio)

	if duracion > 2*time.Second {
		t.Errorf("return took %v (expected <= 2s)", duracion)
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected errors.Is(err, context.Canceled), got: %v", err)
	}

	tope := time.Now().Add(2 * time.Second)
	for {
		killErr := syscall.Kill(-pgid, 0)
		if errors.Is(killErr, syscall.ESRCH) {
			break
		}
		if time.Now().After(tope) {
			t.Fatalf("after 2s group %d did not return ESRCH, last error: %v", pgid, killErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Semaphore part only: canceling a request that waits for a slot neither starts the process nor consumes a slot.
func TestCancelarEsperaCupoSemaforo(t *testing.T) {
	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	coord := nuevoCoordinador(t)

	cfg := DefaultConfig()
	cfg.Limites[Fondo] = 1
	e := New(cfg)

	ctx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx1, Fondo, bin, "helper", "concurrencia", coord.ln.Addr().String())
	}()

	coord.esperarActivos(t, 1, 3*time.Second)

	bandera := filepath.Join(t.TempDir(), "bandera_proceso2.txt")
	ctx2, cancel2 := context.WithCancel(context.Background())

	errCh2 := make(chan error, 1)
	go func() {
		errCh2 <- e.Run(ctx2, Fondo, bin, "helper", "bandera", bandera)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel2()

	var err2 error
	select {
	case err2 = <-errCh2:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for canceled process 2 to return")
	}

	if !errors.Is(err2, context.Canceled) {
		t.Fatalf("expected context.Canceled in process 2, got: %v", err2)
	}

	if _, err := os.Stat(bandera); !os.IsNotExist(err) {
		t.Fatalf("process 2 was wrongly started (flag created)")
	}

	coord.liberarTodos()
	wg.Wait()

	ctx3 := context.Background()
	err3 := e.Run(ctx3, Fondo, bin, "helper", "bandera", bandera)
	if err3 != nil {
		t.Fatalf("process 3 failed to acquire a free slot: %v", err3)
	}
	if _, err := os.Stat(bandera); err != nil {
		t.Fatalf("process 3 did not create the flag: %v", err)
	}
}

// Canceling a paused process, manually or automatically, ends it within 2 s without leaving group processes alive.
func TestCancelarProcesoPausado(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("applies on Linux only")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	t.Run("PausaManual", func(t *testing.T) {
		coord := nuevoCoordinador(t)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()

		p, err := e.Start(ctx, Reproduccion, bin, "helper", "con-hijo", coord.ln.Addr().String())
		if err != nil {
			t.Fatalf("error en Start: %v", err)
		}
		defer func() {
			cancel()
			_ = p.Wait()
		}()

		coord.esperarActivos(t, 1, 3*time.Second)
		coord.mu.Lock()
		pgid := coord.pids[0]
		coord.mu.Unlock()

		if err := syscall.Kill(-pgid, 0); err != nil {
			t.Fatalf("group %d does not respond to signal 0: %v", pgid, err)
		}

		if err := p.Pausar(); err != nil {
			t.Fatalf("error pausing manually: %v", err)
		}
		esperarEstado(t, pgid, "T", 1*time.Second)

		inicio := time.Now()
		cancel()

		waitErr := p.Wait()
		duracion := time.Since(inicio)

		if duracion > 2*time.Second {
			t.Fatalf("canceling the paused process took %v (expected <= 2s)", duracion)
		}
		if !errors.Is(waitErr, context.Canceled) {
			t.Fatalf("expected context.Canceled, got: %v", waitErr)
		}

		tope := time.Now().Add(2 * time.Second)
		for {
			kErr := syscall.Kill(-pgid, 0)
			if errors.Is(kErr, syscall.ESRCH) {
				break
			}
			if time.Now().After(tope) {
				t.Fatalf("after 2s group %d is still alive, kill err: %v", pgid, kErr)
			}
			time.Sleep(10 * time.Millisecond)
		}
	})

	t.Run("PausaAutomatica", func(t *testing.T) {
		coord := nuevoCoordinador(t)
		ctxFondo, cancelFondo := context.WithCancel(context.Background())
		defer cancelFondo()

		pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "con-hijo", coord.ln.Addr().String())
		if err != nil {
			t.Fatalf("error in background Start: %v", err)
		}
		defer func() {
			cancelFondo()
			_ = pFondo.Wait()
		}()

		coord.esperarActivos(t, 1, 3*time.Second)
		coord.mu.Lock()
		pgid := coord.pids[0]
		coord.mu.Unlock()

		if err := syscall.Kill(-pgid, 0); err != nil {
			t.Fatalf("background group %d does not respond to signal 0: %v", pgid, err)
		}

		ctxRep, cancelRep := context.WithCancel(context.Background())
		defer cancelRep()
		pRep, err := e.Start(ctxRep, Reproduccion, bin, "helper", "dormir-largo")
		if err != nil {
			t.Fatalf("error starting playback: %v", err)
		}
		defer func() {
			cancelRep()
			_ = pRep.Wait()
		}()

		esperarEstado(t, pgid, "T", 200*time.Millisecond)

		inicio := time.Now()
		cancelFondo()

		waitErr := pFondo.Wait()
		duracion := time.Since(inicio)

		if duracion > 2*time.Second {
			t.Fatalf("canceling the auto-paused background took %v (expected <= 2s)", duracion)
		}
		if !errors.Is(waitErr, context.Canceled) {
			t.Fatalf("expected context.Canceled, got: %v", waitErr)
		}

		tope := time.Now().Add(2 * time.Second)
		for {
			kErr := syscall.Kill(-pgid, 0)
			if errors.Is(kErr, syscall.ESRCH) {
				break
			}
			if time.Now().After(tope) {
				t.Fatalf("after 2s background group %d is still alive, kill err: %v", pgid, kErr)
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
}

// With 1 MiB on stderr the error carries exactly the last 8192 bytes; with 100 bytes it carries them all; with exit 0 the error is nil.
func TestCapturaStderr(t *testing.T) {
	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())
	ctx := context.Background()

	t.Run("1MiB", func(t *testing.T) {
		const tam1MiB = 1024 * 1024
		esperadosBytes := make([]byte, tam1MiB)
		for i := range esperadosBytes {
			esperadosBytes[i] = byte(i % 256)
		}
		ultimos8192 := esperadosBytes[tam1MiB-8192:]

		err := e.Run(ctx, Reproduccion, bin, "helper", "stderr", strconv.Itoa(tam1MiB), "1")
		if err == nil {
			t.Fatal("expected an error with exit 1, got nil")
		}

		var exitErr *ErrorSalida
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected *ErrorSalida, got %T (%v)", err, err)
		}

		if len(exitErr.Stderr) != 8192 {
			t.Fatalf("stderr length = %d (expected exactly 8192)", len(exitErr.Stderr))
		}

		if !bytes.Equal(exitErr.Stderr, ultimos8192) {
			t.Fatal("the captured 8192 bytes do not exactly match the last 8192 generated")
		}

		if !strings.Contains(err.Error(), string(ultimos8192)) {
			t.Fatal("err.Error() does not include the last 8192 bytes of stderr")
		}
	})

	t.Run("100Bytes", func(t *testing.T) {
		const tam100 = 100
		esperadosBytes := make([]byte, tam100)
		for i := range esperadosBytes {
			esperadosBytes[i] = byte('A' + (i % 26))
		}

		err := e.Run(ctx, Reproduccion, bin, "helper", "stderr", strconv.Itoa(tam100), "1")
		if err == nil {
			t.Fatal("expected an error with exit 1, got nil")
		}

		var exitErr *ErrorSalida
		if !errors.As(err, &exitErr) {
			t.Fatalf("expected *ErrorSalida, got %T (%v)", err, err)
		}

		if len(exitErr.Stderr) != 100 {
			t.Fatalf("stderr length = %d (expected exactly 100)", len(exitErr.Stderr))
		}

		if !bytes.Equal(exitErr.Stderr, esperadosBytes) {
			t.Fatal("the captured 100 bytes do not match the generated ones")
		}

		if !strings.Contains(err.Error(), string(esperadosBytes)) {
			t.Fatal("err.Error() does not include the 100 bytes of stderr")
		}
	})

	t.Run("SalidaCero", func(t *testing.T) {
		err := e.Run(ctx, Reproduccion, bin, "helper", "stderr", "500", "0")
		if err != nil {
			t.Fatalf("with exit 0 the error must be nil, got: %v", err)
		}
	})
}

func TestNoLinux_PausarReanudarNoSoportado(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("non-Linux platform test")
	}
	err := pausarGrupo(1234)
	if err == nil {
		t.Error("expected an error from pausarGrupo on non-Linux")
	}
	err = reanudarGrupo(1234)
	if err == nil {
		t.Error("expected an error from reanudarGrupo on non-Linux")
	}
}
