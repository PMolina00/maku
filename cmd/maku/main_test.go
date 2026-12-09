package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

const tope = 10 * time.Second

var cliente = &http.Client{Timeout: 5 * time.Second}

// entornoBase sets a valid root and clears MAKU_ESCUCHAR.
func entornoBase(t *testing.T) {
	t.Helper()
	t.Setenv("MAKU_DIR_DATOS", t.TempDir())
	t.Setenv("MAKU_RAICES", t.TempDir())
	t.Setenv("MAKU_ESCUCHAR", "")
	// Startup requires ffmpeg and ffprobe; hosts without them use a harmless stand-in.
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Setenv("MAKU_FFMPEG", "/bin/true")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Setenv("MAKU_FFPROBE", "/bin/true")
	}
}

// Startup fails fast, with a clear message, when ffmpeg or ffprobe is missing.
func TestArranqueSinFFmpegOFFprobe(t *testing.T) {
	for _, c := range []struct{ env, nombre string }{{"MAKU_FFMPEG", "ffmpeg"}, {"MAKU_FFPROBE", "ffprobe"}} {
		t.Run(c.nombre, func(t *testing.T) {
			entornoBase(t)
			t.Setenv(c.env, "/nonexistent/"+c.nombre)
			err := ejecutar(context.Background(), []string{"--escuchar", "127.0.0.1:0"}, nil)
			if err == nil || !strings.Contains(err.Error(), c.nombre+" not found or not executable") {
				t.Fatalf("err = %v, want a clear \"not found or not executable\" error", err)
			}
		})
	}
}

// Without --config and without roots the error points at --config.
func TestSinConfigSugiereConfig(t *testing.T) {
	t.Setenv("MAKU_RAICES", "")
	_, err := cargarConfig(nil)
	if err == nil || !strings.Contains(err.Error(), "--config") {
		t.Fatalf("err = %v, want a hint about --config", err)
	}
}

// arrancar runs ejecutar and returns the addresses and the result channel.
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
		t.Fatalf("ejecutar finished before listening: %v", err)
	case <-time.After(tope):
		t.Fatal("timed out waiting for startup")
	}
	return nil, nil
}

func esperarFin(t *testing.T, fin <-chan error) {
	t.Helper()
	select {
	case err := <-fin:
		if err != nil {
			t.Fatalf("unexpected error on shutdown: %v", err)
		}
	case <-time.After(tope):
		t.Fatal("the server did not finish within the limit")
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
		t.Fatalf("on %s: status %d, body %q; want 200 \"ok\"", a, resp.StatusCode, cuerpo)
	}
}

func TestEscuchaEnDosDirecciones(t *testing.T) {
	entornoBase(t)
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()

	addrs, fin := arrancar(t, ctx, []string{"--escuchar", "127.0.0.1:0,127.0.0.1:0"})
	if len(addrs) != 2 {
		t.Fatalf("addresses = %d; want 2", len(addrs))
	}
	if addrs[0].String() == addrs[1].String() {
		t.Fatalf("both addresses are equal: %s", addrs[0])
	}
	for _, a := range addrs {
		comprobarHealthz(t, a)
	}
	cancelar()
	esperarFin(t, fin)
}

// Startup does not fail if Radarr does not respond: Comprobar is not called.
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
		t.Fatalf("Escuchar = %v; want [127.0.0.1:0]", cfg.Escuchar)
	}

	// Without the flag, the environment takes precedence over the file.
	cfg, err = cargarConfig([]string{"--config", ruta})
	if err != nil {
		t.Fatalf("cargarConfig without flag: %v", err)
	}
	if len(cfg.Escuchar) != 1 || cfg.Escuchar[0] != "127.0.0.1:2" {
		t.Fatalf("Escuchar = %v; want [127.0.0.1:2]", cfg.Escuchar)
	}

	// When actually starting, only the flag's address is used.
	ctx, cancelar := context.WithCancel(context.Background())
	defer cancelar()
	addrs, fin := arrancar(t, ctx, []string{"--config", ruta, "--escuchar", "127.0.0.1:0"})
	if len(addrs) != 1 {
		t.Fatalf("addresses = %d; want 1", len(addrs))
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
				t.Fatalf("sending %s: %v", nombre, err)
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
		t.Fatal("the request did not reach the handler")
	}
	cancelar()

	// While the request is in flight, servir cannot have finished.
	select {
	case err := <-fin:
		t.Fatalf("servir finished with a request in flight: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(liberar)
	select {
	case r := <-resp:
		if r.err != nil || r.codigo != http.StatusOK || r.cuerpo != "ok" {
			t.Fatalf("response = %+v; want 200 \"ok\"", r)
		}
	case <-time.After(tope):
		t.Fatal("the in-flight request did not complete")
	}
	esperarFin(t, fin)
}

// "version" and --version print the injected version and do not start the server.
func TestVersion(t *testing.T) {
	old := version
	version = "1.2.3"
	t.Cleanup(func() { version = old })
	for _, arg := range []string{"version", "--version", "-version"} {
		stdout := os.Stdout
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		os.Stdout = w
		err = run(context.Background(), []string{arg})
		w.Close()
		os.Stdout = stdout
		out, _ := io.ReadAll(r)
		if err != nil || string(out) != "maku 1.2.3\n" {
			t.Fatalf("%s: out = %q, err = %v", arg, out, err)
		}
	}
}
