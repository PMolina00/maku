package web

import (
	"bytes"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

type bufferSeguro struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *bufferSeguro) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *bufferSeguro) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func servir(t *testing.T, h http.Handler) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("no se pudo escuchar: %v", err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.Listener.Close()
	srv.Listener = l
	srv.Start()
	t.Cleanup(srv.Close)
	return srv.URL
}

func obtener(t *testing.T, url string) (int, string) {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("petición fallida: %v", err)
	}
	defer resp.Body.Close()
	cuerpo, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(cuerpo)
}

func TestHealthz(t *testing.T) {
	url := servir(t, NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}))
	codigo, cuerpo := obtener(t, url+"/healthz")
	if codigo != 200 || cuerpo != "ok" {
		t.Fatalf("obtenido %d %q, se esperaba 200 \"ok\"", codigo, cuerpo)
	}
}

func TestSolicitudesDesactivadasResponden503(t *testing.T) {
	mux := http.NewServeMux()
	registrarSolicitudesDesactivadas(mux, Deps{})
	url := servir(t, mux)
	for _, ruta := range append(rutasSolicitudes, "/api/solicitudes/42") {
		if codigo, cuerpo := obtener(t, url+ruta); codigo != 503 || strings.TrimSpace(cuerpo) == "" {
			t.Errorf("%s: obtenido %d %q, se esperaba 503 con cuerpo", ruta, codigo, cuerpo)
		}
	}
}

func TestPanicoDevuelve500YSigueVivo(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	mux := http.NewServeMux()
	mux.HandleFunc("GET /panico", func(http.ResponseWriter, *http.Request) { panic("fallo de prueba") })
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	url := servir(t, envolver(logger, mux))

	if codigo, _ := obtener(t, url+"/panico"); codigo != 500 {
		t.Fatalf("obtenido %d, se esperaba 500", codigo)
	}
	if codigo, cuerpo := obtener(t, url+"/healthz"); codigo != 200 || cuerpo != "ok" {
		t.Fatalf("tras el pánico: %d %q", codigo, cuerpo)
	}
}

func TestLogRegistraPeticion(t *testing.T) {
	var buf bufferSeguro
	url := servir(t, NuevoRouter(Deps{Logger: slog.New(slog.NewTextHandler(&buf, nil))}))
	obtener(t, url+"/healthz")
	salida := buf.String()
	for _, esperado := range []string{"GET", "/healthz", "200"} {
		if !strings.Contains(salida, esperado) {
			t.Errorf("el log %q no contiene %q", salida, esperado)
		}
	}
}
