package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

const tope = 10 * time.Second

var cliente = &http.Client{Timeout: 5 * time.Second}

// entornoBase fija una raíz válida y limpia MAKU_ESCUCHAR.
func entornoBase(t *testing.T) {
	t.Helper()
	t.Setenv("MAKU_DIR_DATOS", t.TempDir())
	t.Setenv("MAKU_RAICES", t.TempDir())
	t.Setenv("MAKU_ESCUCHAR", "")
}

// arrancar lanza ejecutar y devuelve las direcciones y el canal del resultado.
func arrancar(t *testing.T, ctx context.Context, args []string) ([]net.Addr, <-chan error) {
	t.Helper()
	dirs := make(chan []net.Addr, 1)
	fin := make(chan error, 1)
	go func() {
		fin <- ejecutar(ctx, args, func(a []net.Addr) { dirs <- a })
	}()
	select {
	case a := <-dirs:
		return a, fin
	case err := <-fin:
		t.Fatalf("ejecutar terminó antes de escuchar: %v", err)
	case <-time.After(tope):
		t.Fatal("tiempo agotado esperando el arranque")
	}
	return nil, nil
}

func esperarFin(t *testing.T, fin <-chan error) {
	t.Helper()
	select {
	case err := <-fin:
		if err != nil {
			t.Fatalf("error inesperado al terminar: %v", err)
		}
	case <-time.After(tope):
		t.Fatal("el servidor no terminó dentro del tope")
	}
}

func comprobarHealthz(t *testing.T, a net.Addr) {
	t.Helper()
	resp, err := cliente.Get("http://" + a.String() + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz en %s: %v", a, err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(cuerpo) != "ok" {
		t.Fatalf("en %s: código %d, cuerpo %q; se esperaba 200 «ok»", a, resp.StatusCode, cuerpo)
	}
}

func TestEscuchaEnDosDirecciones(t *testing.T) {
	entornoBase(t)
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	addrs, fin := arrancar(t, ctx, []string{"--escuchar", "127.0.0.1:0,127.0.0.1:0"})
	if len(addrs) != 2 {
		t.Fatalf("direcciones = %d; se esperaban 2", len(addrs))
	}
	if addrs[0].String() == addrs[1].String() {
		t.Fatalf("las dos direcciones son iguales: %s", addrs[0])
	}
	for _, a := range addrs {
		comprobarHealthz(t, a)
	}
	cancelar()
	esperarFin(t, fin)
}

// El arranque no falla si Radarr no responde: no se llama a Comprobar.
func TestArranqueConRadarrInalcanzable(t *testing.T) {
	entornoBase(t)
	t.Setenv("MAKU_RADARR_URL", "http://127.0.0.1:1")
	t.Setenv("MAKU_RADARR_API_KEY", "k")
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	addrs, fin := arrancar(t, ctx, []string{"--escuchar", "127.0.0.1:0"})
	comprobarHealthz(t, addrs[0])
	cancelar()
	esperarFin(t, fin)
}

func TestEscucharPrevaleceSobreArchivoYEntorno(t *testing.T) {
	raiz := t.TempDir()
	yaml := "raices: [" + raiz + "]\nescuchar: [127.0.0.1:1]\n"
	ruta := filepath.Join(t.TempDir(), "maku.yaml")
	if err := os.WriteFile(ruta, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MAKU_DIR_DATOS", t.TempDir())
	t.Setenv("MAKU_RAICES", "")
	t.Setenv("MAKU_ESCUCHAR", "127.0.0.1:2")

	cfg, err := cargarConfig([]string{"--config", ruta, "--escuchar", "127.0.0.1:0"})
	if err != nil {
		t.Fatalf("cargarConfig: %v", err)
	}
	if len(cfg.Escuchar) != 1 || cfg.Escuchar[0] != "127.0.0.1:0" {
		t.Fatalf("Escuchar = %v; se esperaba [127.0.0.1:0]", cfg.Escuchar)
	}

	// Sin flag, el entorno prevalece sobre el archivo.
	cfg, err = cargarConfig([]string{"--config", ruta})
	if err != nil {
		t.Fatalf("cargarConfig sin flag: %v", err)
	}
	if len(cfg.Escuchar) != 1 || cfg.Escuchar[0] != "127.0.0.1:2" {
		t.Fatalf("Escuchar = %v; se esperaba [127.0.0.1:2]", cfg.Escuchar)
	}

	// Arrancando de verdad, solo se usa la dirección del flag.
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	addrs, fin := arrancar(t, ctx, []string{"--config", ruta, "--escuchar", "127.0.0.1:0"})
	if len(addrs) != 1 {
		t.Fatalf("direcciones = %d; se esperaba 1", len(addrs))
	}
	comprobarHealthz(t, addrs[0])
	cancelar()
	esperarFin(t, fin)
}

func TestApagadoConSenales(t *testing.T) {
	casos := map[string]syscall.Signal{
		"SIGTERM": syscall.SIGTERM,
		"SIGINT":  syscall.SIGINT,
	}
	for nombre, sig := range casos {
		t.Run(nombre, func(t *testing.T) {
			entornoBase(t)
			addrs, fin := arrancar(t, context.Background(), []string{"--escuchar", "127.0.0.1:0"})
			comprobarHealthz(t, addrs[0])

			if err := syscall.Kill(os.Getpid(), sig); err != nil {
				t.Fatalf("enviando %s: %v", nombre, err)
			}
			esperarFin(t, fin)
		})
	}
}

func TestApagadoCompletaPeticionesEnCurso(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entro := make(chan struct{})
	liberar := make(chan struct{})
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(entro)
		<-liberar
		_, _ = w.Write([]byte("ok"))
	})

	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	fin := make(chan error, 1)
	go func() { fin <- servir(ctx, h, []net.Listener{l}, logger) }()

	type respuesta struct {
		codigo int
		cuerpo string
		err    error
	}
	resp := make(chan respuesta, 1)
	go func() {
		r, err := cliente.Get("http://" + l.Addr().String() + "/")
		if err != nil {
			resp <- respuesta{err: err}
			return
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		resp <- respuesta{codigo: r.StatusCode, cuerpo: string(b)}
	}()

	select {
	case <-entro:
	case <-time.After(tope):
		t.Fatal("la petición no llegó al manejador")
	}
	cancelar()

	// Mientras la petición siga en curso, servir no puede haber terminado.
	select {
	case err := <-fin:
		t.Fatalf("servir terminó con una petición en curso: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(liberar)
	select {
	case r := <-resp:
		if r.err != nil || r.codigo != http.StatusOK || r.cuerpo != "ok" {
			t.Fatalf("respuesta = %+v; se esperaba 200 «ok»", r)
		}
	case <-time.After(tope):
		t.Fatal("la petición en curso no se completó")
	}
	esperarFin(t, fin)
}
