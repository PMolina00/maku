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

// ejecutarHelper implementa el subproceso utilizado para probar límites, prioridades,
// cancelación por grupo y captura de stderr.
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
			t.Fatalf("tiempo de espera agotado esperando %d activos, hay %d", n, activos)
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
		return 0, fmt.Errorf("formato no reconocido en /proc/%d/stat: %s", pid, str)
	}
	campos := strings.Fields(str[idx+1:])
	// campos[0] es state (campo 3)
	// campos[16] es nice (campo 19)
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
		return "", fmt.Errorf("formato no reconocido en /proc/%d/stat: %s", pid, str)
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
			t.Fatalf("tiempo agotado esperando estado %s para pid %d (actual: %s, err: %v)", esperado, pid, st, err)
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
			t.Fatalf("tiempo agotado esperando que pid %d no esté en estado %s (actual: %s, err: %v)", pid, noEsperado, st, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// CA-1: límite 2 con 5 procesos.
func TestCA1_Limite2Con5Procesos(t *testing.T) {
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
			t.Fatalf("máximo de activos superó 2: activos=%d, maximos=%d", coord.activos, coord.maximos)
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
		t.Errorf("máximo de procesos vivos simultáneos fue %d (esperado <= 2)", finalMax)
	}
	if total != 5 {
		t.Errorf("procesos totales ejecutados: %d (esperado 5)", total)
	}
}

// CA-2: valores por defecto 4/1.
func TestCA2_ValoresPorDefecto(t *testing.T) {
	def := DefaultConfig()
	if def.Limites[Reproduccion] != 4 {
		t.Errorf("límite por defecto Reproduccion = %d (esperado 4)", def.Limites[Reproduccion])
	}
	if def.Limites[Fondo] != 1 {
		t.Errorf("límite por defecto Fondo = %d (esperado 1)", def.Limites[Fondo])
	}

	e := New(Config{})
	if e.Limite(Reproduccion) != 4 {
		t.Errorf("e.Limite(Reproduccion) = %d (esperado 4)", e.Limite(Reproduccion))
	}
	if e.Limite(Fondo) != 1 {
		t.Errorf("e.Limite(Fondo) = %d (esperado 1)", e.Limite(Fondo))
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	ctx := context.Background()

	// Probar 5 procesos de reproducción con default (deben correr máx 4 simultáneos)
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
		t.Errorf("reproducción superó límite 4: %d", maxRep)
	}
	for i := 0; i < 5; i++ {
		coordRep.esperarPids(t, i+1, 3*time.Second)
		coordRep.liberarUno()
	}
	wgRep.Wait()

	// Probar 2 procesos de fondo con default (deben correr máx 1 simultáneo)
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
		t.Errorf("fondo superó límite 1: %d", maxFondo)
	}
	for i := 0; i < 2; i++ {
		coordFondo.esperarPids(t, i+1, 3*time.Second)
		coordFondo.liberarUno()
	}
	wgFondo.Wait()
}

// CA-3: la reproducción arranca en menos de 200 ms con el fondo lleno.
func TestCA3_ReproduccionArrancaRapidoConFondoLleno(t *testing.T) {
	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	coordFondo := nuevoCoordinador(t)
	coordRep := nuevoCoordinador(t)

	cfg := DefaultConfig()
	cfg.Limites[Fondo] = 1
	e := New(cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// 1. Llenamos el fondo
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx, Fondo, bin, "helper", "concurrencia", coordFondo.ln.Addr().String())
	}()

	coordFondo.esperarActivos(t, 1, 3*time.Second)

	// 2. Medimos tiempo de arranque de la reproducción
	inicio := time.Now()
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = e.Run(ctx, Reproduccion, bin, "helper", "concurrencia", coordRep.ln.Addr().String())
	}()

	coordRep.esperarActivos(t, 1, 200*time.Millisecond)
	duracion := time.Since(inicio)

	if duracion >= 200*time.Millisecond {
		t.Fatalf("la reproducción tardó %v (esperado < 200ms)", duracion)
	}

	coordRep.liberarTodos()
	coordFondo.liberarTodos()
	wg.Wait()
}

// CA-4: en Linux, comparar el campo 19 de /proc/<pid>/stat y el valor de ioprio_get.
func TestCA4_PrioridadLinuxStatEIOPrio(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-4 solo aplica en Linux")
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

	// Probar clase Fondo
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
		t.Fatalf("error leyendo stat de fondo (%d): %v", pidFondo, err)
	}
	if niceFondo != 10 {
		t.Errorf("nice fondo en campo 19 de /proc/%d/stat = %d (esperado 10)", pidFondo, niceFondo)
	}

	ioprioFondo, err := ObtenerIOPrio(pidFondo)
	if err != nil {
		t.Fatalf("error en ioprio_get para fondo (%d): %v", pidFondo, err)
	}
	esperadoFondo := IOPrioValor(IOPrioClassBE, 7)
	if ioprioFondo != esperadoFondo {
		t.Errorf("ioprio_get fondo = %d (esperado %d)", ioprioFondo, esperadoFondo)
	}

	coord.liberarTodos()
	wg.Wait()

	// Probar clase Reproducción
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
		t.Fatalf("error leyendo stat de reproducción (%d): %v", pidRep, err)
	}
	if niceRep != 0 {
		t.Errorf("nice reproducción en campo 19 de /proc/%d/stat = %d (esperado 0)", pidRep, niceRep)
	}

	ioprioRep, err := ObtenerIOPrio(pidRep)
	if err != nil {
		t.Fatalf("error en ioprio_get para reproducción (%d): %v", pidRep, err)
	}
	esperadoRep := IOPrioValor(IOPrioClassBE, 0)
	if ioprioRep != esperadoRep {
		t.Errorf("ioprio_get reproducción = %d (esperado %d)", ioprioRep, esperadoRep)
	}

	coordRep.liberarTodos()
	wg.Wait()
}

// CA-5: en no Linux no se devuelve error por nice/ionice.
func TestCA5_NoLinuxSinErrorNiceIonice(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("prueba específica de comportamiento en no-Linux")
	}
	err := aplicarPrioridad(os.Getpid(), Prioridad{Nice: 10, IOPrio: 16391})
	if err != nil {
		t.Errorf("aplicarPrioridad en no-Linux devolvió error inesperado: %v", err)
	}
}

// CA-6: tras pausar, el estado es 'T' y el contador del helper no avanza en 500 ms;
// tras reanudar, el contador avanza y el error es nil.
func TestCA6_PausaManualContadorHelper(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-6 aplica en Linux")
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
		t.Fatalf("PID inválido: %d", pid)
	}

	// Esperar a que empiece a contar (al menos c >= 2)
	tope := time.Now().Add(3 * time.Second)
	for {
		c := leerContador(ruta)
		if c >= 2 {
			break
		}
		if time.Now().After(tope) {
			t.Fatalf("timeout esperando inicio de contador, valor actual: %d", c)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Pausar proceso manualmente
	if err := p.Pausar(); err != nil {
		t.Fatalf("error al pausar: %v", err)
	}

	// Verificar que el estado pasa a 'T'
	esperarEstado(t, pid, "T", 1*time.Second)

	// Verificar que el contador no avanza en 500 ms
	c1 := leerContador(ruta)
	time.Sleep(500 * time.Millisecond)
	c2 := leerContador(ruta)
	if c1 != c2 {
		t.Fatalf("el contador avanzó durante la pausa: antes=%d, después=%d", c1, c2)
	}

	// Reanudar proceso
	if err := p.Reanudar(); err != nil {
		t.Fatalf("error al reanudar: %v", err)
	}

	// Verificar que el contador avanza
	tope = time.Now().Add(3 * time.Second)
	for {
		c3 := leerContador(ruta)
		if c3 > c2 {
			break
		}
		if time.Now().After(tope) {
			t.Fatalf("el contador no avanzó tras reanudar: c2=%d, c3=%d", c2, c3)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Esperar a que el proceso termine con salida 0 (error nil)
	waitErr := p.Wait()
	if waitErr != nil {
		t.Fatalf("se esperaba error nil tras terminar contador, llegó: %v", waitErr)
	}
}

// CA-7: el fondo pasa a 'T' en ≤200 ms al arrancar una reproducción y solo se reanuda al terminar la segunda reproducción.
func TestCA7_PausaAutomaticaFondoConReproducciones(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-7 aplica en Linux")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ctxFondo, cancelFondo := context.WithCancel(context.Background())
	defer cancelFondo()

	// 1. Arrancar fondo
	pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar fondo: %v", err)
	}
	defer func() {
		cancelFondo()
		_ = pFondo.Wait()
	}()

	pidFondo := pFondo.PID()
	esperarNoEstado(t, pidFondo, "T", 1*time.Second)

	// 2. Arrancar primera reproducción y medir tiempo a 'T'
	ctxRep1, cancelRep1 := context.WithCancel(context.Background())
	inicio := time.Now()
	pRep1, err := e.Start(ctxRep1, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar reproducción 1: %v", err)
	}
	defer func() {
		cancelRep1()
		_ = pRep1.Wait()
	}()

	esperarEstado(t, pidFondo, "T", 200*time.Millisecond)
	duracion := time.Since(inicio)
	if duracion > 200*time.Millisecond {
		t.Fatalf("el fondo tardó %v en pasar a 'T' (esperado <= 200ms)", duracion)
	}

	// 3. Arrancar segunda reproducción
	ctxRep2, cancelRep2 := context.WithCancel(context.Background())
	pRep2, err := e.Start(ctxRep2, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar reproducción 2: %v", err)
	}
	defer func() {
		cancelRep2()
		_ = pRep2.Wait()
	}()

	// 4. Terminar primera reproducción
	cancelRep1()
	_ = pRep1.Wait()

	// 5. Verificar que el fondo sigue en 'T' (solo se reanuda al terminar la segunda)
	time.Sleep(100 * time.Millisecond)
	st, err := leerEstadoProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error leyendo estado de fondo: %v", err)
	}
	if st != "T" {
		t.Fatalf("el fondo se reanudó antes de terminar la segunda reproducción (estado: %s)", st)
	}

	// 6. Terminar segunda reproducción
	cancelRep2()
	_ = pRep2.Wait()

	// 7. Verificar que el fondo se reanuda (sale de 'T')
	esperarNoEstado(t, pidFondo, "T", 1*time.Second)
}

// CA-8: un fondo lanzado con una reproducción activa queda pausado.
func TestCA8_FondoLanzadoConReproduccionNacePausado(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-8 aplica en Linux")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ctxRep, cancelRep := context.WithCancel(context.Background())
	defer cancelRep()

	pRep, err := e.Start(ctxRep, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar reproducción: %v", err)
	}
	defer func() {
		cancelRep()
		_ = pRep.Wait()
	}()

	esperarNoEstado(t, pRep.PID(), "T", 1*time.Second)

	// Lanzar fondo con reproducción activa
	ctxFondo, cancelFondo := context.WithCancel(context.Background())
	defer cancelFondo()

	pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar fondo: %v", err)
	}
	defer func() {
		cancelFondo()
		_ = pFondo.Wait()
	}()

	pidFondo := pFondo.PID()
	// Verificar que queda pausado en 'T'
	esperarEstado(t, pidFondo, "T", 200*time.Millisecond)

	time.Sleep(100 * time.Millisecond)
	st, err := leerEstadoProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error leyendo estado de fondo: %v", err)
	}
	if st != "T" {
		t.Fatalf("se esperaba estado 'T' para fondo nacido con reproducción activa, actual: %s", st)
	}

	// Al terminar la reproducción debe reanudarse
	cancelRep()
	_ = pRep.Wait()

	esperarNoEstado(t, pidFondo, "T", 1*time.Second)
}

// CA-9: una pausa manual sigue en 'T' 500 ms después de terminar la última reproducción.
func TestCA9_PausaManualPrevaleceTrasTerminarReproduccion(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-9 aplica en Linux")
	}

	t.Setenv(envHelper, "1")
	bin := binarioTest(t)
	e := New(DefaultConfig())

	ctxFondo, cancelFondo := context.WithCancel(context.Background())
	defer cancelFondo()

	pFondo, err := e.Start(ctxFondo, Fondo, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar fondo: %v", err)
	}
	defer func() {
		cancelFondo()
		_ = pFondo.Wait()
	}()

	pidFondo := pFondo.PID()
	esperarNoEstado(t, pidFondo, "T", 1*time.Second)

	// Arrancar reproducción
	ctxRep, cancelRep := context.WithCancel(context.Background())
	pRep, err := e.Start(ctxRep, Reproduccion, bin, "helper", "dormir-largo")
	if err != nil {
		t.Fatalf("error al arrancar reproducción: %v", err)
	}
	defer func() {
		cancelRep()
		_ = pRep.Wait()
	}()

	// Fondo pasa a 'T' automáticamente
	esperarEstado(t, pidFondo, "T", 200*time.Millisecond)

	// Pausar fondo manualmente (la pausa manual debe prevalecer)
	if err := pFondo.Pausar(); err != nil {
		t.Fatalf("error al pausar fondo manualmente: %v", err)
	}

	// Terminar la última reproducción
	cancelRep()
	_ = pRep.Wait()

	// Comprobar que tras 500 ms sigue en 'T'
	time.Sleep(500 * time.Millisecond)
	st, err := leerEstadoProcStat(pidFondo)
	if err != nil {
		t.Fatalf("error leyendo estado de fondo: %v", err)
	}
	if st != "T" {
		t.Fatalf("tras 500 ms de terminar reproducción, fondo no está en 'T': %s", st)
	}

	// Reanudar manualmente
	if err := pFondo.Reanudar(); err != nil {
		t.Fatalf("error al reanudar fondo: %v", err)
	}

	esperarNoEstado(t, pidFondo, "T", 1*time.Second)
}

// CA-10: cancelar un proceso con hijo retorna en ≤2 s, errors.Is(err, context.Canceled) se cumple y kill(-pgid,0) devuelve ESRCH.
func TestCA10_CancelarProcesoConHijo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-10 aplica en Linux (grupos de procesos y kill(-pgid, 0))")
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

	// Comprobar que el grupo está vivo antes de cancelar
	if err := syscall.Kill(-pgid, 0); err != nil {
		t.Fatalf("el grupo %d no responde a señal 0: %v", pgid, err)
	}

	inicio := time.Now()
	cancel()

	var err error
	select {
	case err = <-errCh:
	case <-time.After(2 * time.Second):
		t.Fatal("Run tardó más de 2 segundos en retornar tras cancelar")
	}
	duracion := time.Since(inicio)

	if duracion > 2*time.Second {
		t.Errorf("el retorno tardó %v (esperado <= 2s)", duracion)
	}

	if !errors.Is(err, context.Canceled) {
		t.Errorf("se esperaba errors.Is(err, context.Canceled), llegó: %v", err)
	}

	tope := time.Now().Add(2 * time.Second)
	for {
		killErr := syscall.Kill(-pgid, 0)
		if errors.Is(killErr, syscall.ESRCH) {
			break
		}
		if time.Now().After(tope) {
			t.Fatalf("tras 2s el grupo %d no devolvió ESRCH, último error: %v", pgid, killErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// CA-11, solo la parte del semáforo: cancelar una petición que espera cupo no lanza el proceso ni consume cupo.
func TestCA11_CancelarEsperaCupoSemaforo(t *testing.T) {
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
		t.Fatal("timeout esperando retorno de proceso 2 cancelado")
	}

	if !errors.Is(err2, context.Canceled) {
		t.Fatalf("se esperaba context.Canceled en proceso 2, llegó: %v", err2)
	}

	if _, err := os.Stat(bandera); !os.IsNotExist(err) {
		t.Fatalf("el proceso 2 se lanzó indebidamente (bandera creada)")
	}

	coord.liberarTodos()
	wg.Wait()

	ctx3 := context.Background()
	err3 := e.Run(ctx3, Fondo, bin, "helper", "bandera", bandera)
	if err3 != nil {
		t.Fatalf("proceso 3 falló al adquirir cupo libre: %v", err3)
	}
	if _, err := os.Stat(bandera); err != nil {
		t.Fatalf("proceso 3 no creó la bandera: %v", err)
	}
}

// CA-11: cancelar un proceso pausado, manual o automáticamente, lo termina en ≤2 s sin dejar procesos del grupo vivos.
func TestCA11_CancelarProcesoPausado(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("CA-11 aplica en Linux")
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
			t.Fatalf("el grupo %d no responde a señal 0: %v", pgid, err)
		}

		if err := p.Pausar(); err != nil {
			t.Fatalf("error al pausar manualmente: %v", err)
		}
		esperarEstado(t, pgid, "T", 1*time.Second)

		inicio := time.Now()
		cancel()

		waitErr := p.Wait()
		duracion := time.Since(inicio)

		if duracion > 2*time.Second {
			t.Fatalf("cancelar proceso pausado tardó %v (esperado <= 2s)", duracion)
		}
		if !errors.Is(waitErr, context.Canceled) {
			t.Fatalf("se esperaba context.Canceled, llegó: %v", waitErr)
		}

		tope := time.Now().Add(2 * time.Second)
		for {
			kErr := syscall.Kill(-pgid, 0)
			if errors.Is(kErr, syscall.ESRCH) {
				break
			}
			if time.Now().After(tope) {
				t.Fatalf("tras 2s el grupo %d sigue vivo, kill err: %v", pgid, kErr)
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
			t.Fatalf("error en Start fondo: %v", err)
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
			t.Fatalf("el grupo de fondo %d no responde a señal 0: %v", pgid, err)
		}

		ctxRep, cancelRep := context.WithCancel(context.Background())
		defer cancelRep()
		pRep, err := e.Start(ctxRep, Reproduccion, bin, "helper", "dormir-largo")
		if err != nil {
			t.Fatalf("error arrancando reproducción: %v", err)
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
			t.Fatalf("cancelar fondo auto-pausado tardó %v (esperado <= 2s)", duracion)
		}
		if !errors.Is(waitErr, context.Canceled) {
			t.Fatalf("se esperaba context.Canceled, llegó: %v", waitErr)
		}

		tope := time.Now().Add(2 * time.Second)
		for {
			kErr := syscall.Kill(-pgid, 0)
			if errors.Is(kErr, syscall.ESRCH) {
				break
			}
			if time.Now().After(tope) {
				t.Fatalf("tras 2s el grupo de fondo %d sigue vivo, kill err: %v", pgid, kErr)
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
}

// CA-12: con 1 MiB en stderr el error trae exactamente los últimos 8192 bytes; con 100 bytes los trae completos; con salida 0 el error es nil.
func TestCA12_CapturaStderr(t *testing.T) {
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
			t.Fatal("se esperaba error con salida 1, llegó nil")
		}

		var exitErr *ErrorSalida
		if !errors.As(err, &exitErr) {
			t.Fatalf("se esperaba *ErrorSalida, llegó %T (%v)", err, err)
		}

		if len(exitErr.Stderr) != 8192 {
			t.Fatalf("longitud de stderr = %d (esperado exactamente 8192)", len(exitErr.Stderr))
		}

		if !bytes.Equal(exitErr.Stderr, ultimos8192) {
			t.Fatal("los 8192 bytes capturados no coinciden exactamente con los últimos 8192 generados")
		}

		if !strings.Contains(err.Error(), string(ultimos8192)) {
			t.Fatal("err.Error() no incluye los últimos 8192 bytes de stderr")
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
			t.Fatal("se esperaba error con salida 1, llegó nil")
		}

		var exitErr *ErrorSalida
		if !errors.As(err, &exitErr) {
			t.Fatalf("se esperaba *ErrorSalida, llegó %T (%v)", err, err)
		}

		if len(exitErr.Stderr) != 100 {
			t.Fatalf("longitud de stderr = %d (esperado exactamente 100)", len(exitErr.Stderr))
		}

		if !bytes.Equal(exitErr.Stderr, esperadosBytes) {
			t.Fatal("los 100 bytes capturados no coinciden con los generados")
		}

		if !strings.Contains(err.Error(), string(esperadosBytes)) {
			t.Fatal("err.Error() no incluye los 100 bytes de stderr")
		}
	})

	t.Run("SalidaCero", func(t *testing.T) {
		err := e.Run(ctx, Reproduccion, bin, "helper", "stderr", "500", "0")
		if err != nil {
			t.Fatalf("con salida 0 el error debe ser nil, llegó: %v", err)
		}
	})
}

func TestNoLinux_PausarReanudarNoSoportado(t *testing.T) {
	if runtime.GOOS == "linux" {
		t.Skip("prueba específica de plataformas no Linux")
	}
	err := pausarGrupo(1234)
	if err == nil {
		t.Error("se esperaba error en pausarGrupo en no-Linux")
	}
	err = reanudarGrupo(1234)
	if err == nil {
		t.Error("se esperaba error en reanudarGrupo en no-Linux")
	}
}
