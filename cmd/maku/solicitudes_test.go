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

// aceptSolStore abre un store real en un directorio temporal.
func aceptSolStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.Abrir(filepath.Join(t.TempDir(), "maku.db"))
	if err != nil {
		t.Fatalf("abriendo el store: %v", err)
	}
	t.Cleanup(func() { st.Cerrar() })
	return st
}

// aceptSolCfg devuelve una configuración con solo los campos de arr indicados.
func aceptSolCfg(radarrURL, radarrClave, sonarrURL, sonarrClave string) *config.Config {
	return &config.Config{
		RadarrURL: radarrURL, RadarrClave: radarrClave,
		SonarrURL: sonarrURL, SonarrClave: sonarrClave,
	}
}

// CA-2: sin TMDB el servicio es nil y se registra un único aviso.
func TestAceptacionSolicitudesSinTMDB(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	cfg := aceptSolCfg("http://127.0.0.1:1", "k", "http://127.0.0.1:1", "k")

	svc := construirSolicitudes(cfg, aceptSolStore(t), nil, logger)
	if svc != nil {
		t.Fatal("con TMDB sin configurar se esperaba un servicio nil")
	}
	var avisos []string
	for _, l := range strings.Split(buf.String(), "\n") {
		if strings.Contains(l, "level=WARN") {
			avisos = append(avisos, l)
		}
	}
	if len(avisos) != 1 {
		t.Fatalf("avisos = %d; se esperaba 1. Log: %q", len(avisos), buf.String())
	}
	if !strings.Contains(strings.ToLower(avisos[0]), "solicitud") {
		t.Fatalf("el aviso no habla de las solicitudes: %q", avisos[0])
	}
}

// CA-3: Disponibilidad según qué cliente arr está configurado.
func TestAceptacionSolicitudesDisponibilidad(t *testing.T) {
	casos := []struct {
		nombre          string
		cfg             *config.Config
		pelicula, serie bool
	}{
		{"solo radarr", aceptSolCfg("http://radarr.test", "k", "", ""), true, false},
		{"solo sonarr", aceptSolCfg("", "", "http://sonarr.test", "k"), false, true},
		{"ambos", aceptSolCfg("http://radarr.test", "k", "http://sonarr.test", "k"), true, true},
		{"ninguno", aceptSolCfg("", "", "", ""), false, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			svc := construirSolicitudes(c.cfg, aceptSolStore(t), meta.Nuevo("clave", "es-MX"), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
			if svc == nil {
				t.Fatal("con TMDB configurado se esperaba un servicio no nil")
			}
			if got := svc.Disponibilidad("movie"); got != c.pelicula {
				t.Errorf("Disponibilidad(movie) = %v; se esperaba %v", got, c.pelicula)
			}
			if got := svc.Disponibilidad("show"); got != c.serie {
				t.Errorf("Disponibilidad(show) = %v; se esperaba %v", got, c.serie)
			}
		})
	}
}

// CA-4: con url o api_key incompletos el cliente no se construye (interfaz nula, no puntero nil dentro).
// Si se colara un *arr.Radarr/*arr.Sonarr nil en la interfaz, Disponibilidad daría true.
func TestAceptacionSolicitudesClienteIncompleto(t *testing.T) {
	casos := []struct {
		nombre, url, clave string
	}{
		{"solo url", "http://arr.test", ""},
		{"solo api_key", "", "k"},
		{"ninguno", "", ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			cfg := aceptSolCfg(c.url, c.clave, c.url, c.clave)
			svc := construirSolicitudes(cfg, aceptSolStore(t), meta.Nuevo("clave", "es-MX"), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
			if svc == nil {
				t.Fatal("con TMDB configurado se esperaba un servicio no nil")
			}
			if svc.Disponibilidad("movie") {
				t.Error("Radarr incompleto: Disponibilidad(movie) debería ser false")
			}
			if svc.Disponibilidad("show") {
				t.Error("Sonarr incompleto: Disponibilidad(show) debería ser false")
			}
		})
	}
}

// CA-5: construir el servicio no hace ninguna petición a Radarr ni a Sonarr.
func TestAceptacionSolicitudesNoContactaConArr(t *testing.T) {
	var peticiones atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		peticiones.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(srv.Close)

	cfg := aceptSolCfg(srv.URL, "k", srv.URL, "k")
	svc := construirSolicitudes(cfg, aceptSolStore(t), meta.Nuevo("clave", "es-MX"), slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
	if svc == nil {
		t.Fatal("se esperaba un servicio no nil")
	}
	if n := peticiones.Load(); n != 0 {
		t.Fatalf("peticiones a Radarr/Sonarr = %d; se esperaban 0", n)
	}
}
