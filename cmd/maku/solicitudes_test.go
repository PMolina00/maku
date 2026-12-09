package main

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/PMolina00/maku/internal/config"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/store"
)

// aceptSolStore opens a real store in a temporary directory.
func aceptSolStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "maku.db"))
	if err != nil {
		t.Fatalf("opening the store: %v", err)
	}
	t.Cleanup(func() { st.Cerrar() })
	return st
}

// aceptSolCfg returns a configuration with only the given arr fields.
func aceptSolCfg(radarrURL, radarrClave, sonarrURL, sonarrClave string) *config.Config {
	return &config.Config{
		RadarrURL: radarrURL, RadarrClave: radarrClave,
		SonarrURL: sonarrURL, SonarrClave: sonarrClave,
	}
}

// without TMDB the service is nil and a single warning is logged.
func TestSolicitudesSinTMDB(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg := aceptSolCfg("http://127.0.0.1:1", "k", "http://127.0.0.1:1", "k")

	svc := construirSolicitudes(cfg, aceptSolStore(t), nil, logger)
	if svc != nil {
		t.Fatal("with TMDB unconfigured a nil service was expected")
	}
	var avisos []string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, "level=WARN") {
			avisos = append(avisos, l)
		}
	}
	if len(avisos) != 1 {
		t.Fatalf("warnings = %d; want 1. Log: %q", len(avisos), buf.String())
	}
	if !strings.Contains(strings.ToLower(avisos[0]), "request") {
		t.Fatalf("the warning does not mention requests: %q", avisos[0])
	}
}

// Disponibilidad depends on which arr client is configured.
func TestSolicitudesDisponibilidad(t *testing.T) {
	casos := []struct {
		nombre          string
		cfg             *config.Config
		pelicula, serie bool
	}{
		{"radarr only", aceptSolCfg("http://radarr.test", "k", "", ""), true, false},
		{"sonarr only", aceptSolCfg("", "", "http://sonarr.test", "k"), false, true},
		{"both", aceptSolCfg("http://radarr.test", "k", "http://sonarr.test", "k"), true, true},
		{"none", aceptSolCfg("", "", "", ""), false, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			svc := construirSolicitudes(c.cfg, aceptSolStore(t), meta.Nuevo("clave", "es-MX"), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
			if svc == nil {
				t.Fatal("with TMDB configured a non-nil service was expected")
			}
			if got := svc.Disponibilidad("movie"); got != c.pelicula {
				t.Errorf("Disponibilidad(movie) = %v; want %v", got, c.pelicula)
			}
			if got := svc.Disponibilidad("show"); got != c.serie {
				t.Errorf("Disponibilidad(show) = %v; want %v", got, c.serie)
			}
		})
	}
}

// with an incomplete url or api_key the client is not built (nil interface, not a nil pointer inside).
// If a nil *arr.Radarr/*arr.Sonarr slipped into the interface, Disponibilidad would be true.
func TestSolicitudesClienteIncompleto(t *testing.T) {
	casos := []struct {
		nombre, url, clave string
	}{
		{"url only", "http://arr.test", ""},
		{"api_key only", "", "k"},
		{"none", "", ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			cfg := aceptSolCfg(c.url, c.clave, c.url, c.clave)
			svc := construirSolicitudes(cfg, aceptSolStore(t), meta.Nuevo("clave", "es-MX"), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
			if svc == nil {
				t.Fatal("with TMDB configured a non-nil service was expected")
			}
			if svc.Disponibilidad("movie") {
				t.Error("incomplete Radarr: Disponibilidad(movie) should be false")
			}
			if svc.Disponibilidad("show") {
				t.Error("incomplete Sonarr: Disponibilidad(show) should be false")
			}
		})
	}
}

// building the service makes no request to Radarr or Sonarr.
func TestSolicitudesNoContactaConArr(t *testing.T) {
	var peticiones atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		peticiones.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	cfg := aceptSolCfg(srv.URL, "k", srv.URL, "k")
	svc := construirSolicitudes(cfg, aceptSolStore(t), meta.Nuevo("clave", "es-MX"), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if svc == nil {
		t.Fatal("a non-nil service was expected")
	}
	if n := peticiones.Load(); n != 0 {
		t.Fatalf("requests to Radarr/Sonarr = %d; want 0", n)
	}
}
