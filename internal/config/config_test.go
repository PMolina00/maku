package config

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// limpiarEntorno leaves all MAKU_* variables unset during the test.
func limpiarEntorno(t *testing.T) {
	t.Helper()
	for _, kv := range os.Environ() {
		if clave, _, _ := strings.Cut(kv, "="); strings.HasPrefix(clave, "MAKU_") {
			t.Setenv(clave, "")
		}
	}
}

func escribirYAML(t *testing.T, contenido string) string {
	t.Helper()
	ruta := filepath.Join(t.TempDir(), "maku.yaml")
	if err := os.WriteFile(ruta, []byte(contenido), 0o600); err != nil {
		t.Fatal(err)
	}
	return ruta
}

func TestCargarYAMLCompleto(t *testing.T) {
	limpiarEntorno(t)
	r1, r2 := t.TempDir(), t.TempDir()
	ruta := escribirYAML(t, `
raices: ["`+r1+`", "`+r2+`"]
escuchar: ["127.0.0.1:9000", "127.0.0.2:9001"]
ffmpeg: /usr/bin/ffmpeg
ffprobe: /usr/bin/ffprobe
dir_datos: /datos
dir_cache: /cache
max_sesiones: 3
sesion_inactiva: 30s
`)
	cfg, err := Cargar(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Raices) != 2 || cfg.Raices[0] != r1 || cfg.Raices[1] != r2 {
		t.Errorf("unexpected roots: %v", cfg.Raices)
	}
	if len(cfg.Escuchar) != 2 || cfg.Escuchar[1] != "127.0.0.2:9001" {
		t.Errorf("unexpected listen addresses: %v", cfg.Escuchar)
	}
	if cfg.FFmpeg != "/usr/bin/ffmpeg" || cfg.FFprobe != "/usr/bin/ffprobe" ||
		cfg.DirDatos != "/datos" || cfg.DirCache != "/cache" {
		t.Errorf("unexpected paths: %+v", cfg)
	}
	if cfg.MaxSesiones != 3 || cfg.SesionInactiva != 30*time.Second {
		t.Errorf("unexpected limits: %d %v", cfg.MaxSesiones, cfg.SesionInactiva)
	}
}

func TestEntornoPisaArchivo(t *testing.T) {
	limpiarEntorno(t)
	r1, r2 := t.TempDir(), t.TempDir()
	ruta := escribirYAML(t, `
raices: ["`+r1+`"]
escuchar: ["127.0.0.1:9000"]
ffmpeg: /del/archivo/ffmpeg
`)
	t.Setenv("MAKU_ESCUCHAR", "127.0.0.1:9100, 127.0.0.1:9101")
	t.Setenv("MAKU_RAICES", r2)
	t.Setenv("MAKU_FFMPEG", "/del/entorno/ffmpeg")

	cfg, err := Cargar(ruta)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Escuchar) != 2 || cfg.Escuchar[0] != "127.0.0.1:9100" || cfg.Escuchar[1] != "127.0.0.1:9101" {
		t.Errorf("the environment listen addresses do not override the file: %v", cfg.Escuchar)
	}
	if len(cfg.Raices) != 1 || cfg.Raices[0] != r2 {
		t.Errorf("the environment roots do not override the file: %v", cfg.Raices)
	}
	if cfg.FFmpeg != "/del/entorno/ffmpeg" {
		t.Errorf("ffmpeg = %q", cfg.FFmpeg)
	}
}

func TestDefaultsSoloConRaices(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	t.Setenv("MAKU_RAICES", raiz)

	cfg, err := Cargar("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FFmpeg != "ffmpeg" || cfg.FFprobe != "ffprobe" {
		t.Errorf("default binaries: %q %q", cfg.FFmpeg, cfg.FFprobe)
	}
	if cfg.DirCache != "/var/cache/maku" || cfg.DirDatos == "" {
		t.Errorf("default directories: %q %q", cfg.DirDatos, cfg.DirCache)
	}
	if cfg.MaxSesiones != 2 || cfg.MaxTrabajosFondo != 1 || cfg.SesionInactiva != 60*time.Second {
		t.Errorf("default limits: %+v", cfg)
	}
	if cfg.CacheSegmentosMax != 2<<30 || cfg.CacheOptimizadosMax != 10<<30 {
		t.Errorf("default cache caps: %d %d", cfg.CacheSegmentosMax, cfg.CacheOptimizadosMax)
	}
	if cfg.NiceReproduccion != 5 || cfg.NiceFondo != 19 || cfg.HilosAudio != 1 {
		t.Errorf("default priorities: %+v", cfg)
	}
}

func TestEscuchaPorDefectoEsLoopback8097(t *testing.T) {
	limpiarEntorno(t)
	t.Setenv("MAKU_RAICES", t.TempDir())

	cfg, err := Cargar("")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Escuchar) != 1 {
		t.Fatalf("expected a single address, got %v", cfg.Escuchar)
	}
	host, puerto, err := net.SplitHostPort(cfg.Escuchar[0])
	if err != nil {
		t.Fatal(err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		t.Fatalf("the default listen host cannot be %q", host)
	}
	if host != "127.0.0.1" {
		t.Errorf("default host = %q, want 127.0.0.1", host)
	}
	if puerto != "8097" {
		t.Errorf("default port = %q, want 8097", puerto)
	}
}

func TestScanTokenCortoFalla(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	if _, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\nscan.token: corto\n")); err == nil ||
		!strings.Contains(err.Error(), "scan.token") {
		t.Fatalf("expected an error for a short token, got %v", err)
	}
	cfg, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\nscan.token: 0123456789abcdef\n")) // gitleaks:allow (test value)
	if err != nil || cfg.ScanToken != "0123456789abcdef" {
		t.Fatalf("valid token: %v", err)
	}
}

func TestErrorSinRaices(t *testing.T) {
	limpiarEntorno(t)
	_, err := Cargar("")
	if !errors.Is(err, ErrSinRaices) {
		t.Fatalf("expected ErrSinRaices, got %v", err)
	}
}

// TestEjemploDeDespliegueCarga checks that deploy/maku.example.yaml loads
// with the real function. The example's root does not exist on the test machine, so
// it is replaced by a temporary directory.
func TestEjemploDeDespliegueCarga(t *testing.T) {
	limpiarEntorno(t)
	datos, err := os.ReadFile("../../deploy/maku.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	raiz := t.TempDir()
	ruta := escribirYAML(t, strings.ReplaceAll(string(datos), "/srv/media", raiz))

	cfg, err := Cargar(ruta)
	if err != nil {
		t.Fatalf("loading deploy/maku.example.yaml: %v", err)
	}
	if len(cfg.Raices) != 1 || cfg.Raices[0] != raiz {
		t.Errorf("roots = %v, want [%s]", cfg.Raices, raiz)
	}
	if len(cfg.Escuchar) != 1 || cfg.Escuchar[0] != "127.0.0.1:8097" {
		t.Errorf("listen = %v, want [127.0.0.1:8097]", cfg.Escuchar)
	}
	if cfg.DirDatos != "/var/lib/maku" || cfg.DirCache != "/var/cache/maku" {
		t.Errorf("directories = %q %q", cfg.DirDatos, cfg.DirCache)
	}
	if cfg.PasswordHash != "" {
		t.Errorf("the example must not include a password hash: %q", cfg.PasswordHash)
	}
	for _, srv := range []string{"radarr", "sonarr"} {
		for _, c := range []string{"url", "api_key", "perfil_calidad", "carpeta_raiz"} {
			if !strings.Contains(string(datos), "\n# "+srv+"."+c+": \"") {
				t.Errorf("missing commented key %s.%s", srv, c)
			}
		}
	}
	vacios := []string{cfg.RadarrURL, cfg.RadarrClave, cfg.RadarrPerfil, cfg.RadarrRaiz,
		cfg.SonarrURL, cfg.SonarrClave, cfg.SonarrPerfil, cfg.SonarrRaiz}
	for i, v := range vacios {
		if v != "" {
			t.Errorf("Radarr/Sonarr field %d = %q, want empty", i, v)
		}
	}
}

func TestErrorRaizInexistente(t *testing.T) {
	limpiarEntorno(t)
	falta := filepath.Join(t.TempDir(), "no-existe")
	t.Setenv("MAKU_RAICES", t.TempDir()+","+falta)

	_, err := Cargar("")
	if !errors.Is(err, ErrRaizNoExiste) {
		t.Fatalf("expected ErrRaizNoExiste, got %v", err)
	}
	if !strings.Contains(err.Error(), falta) {
		t.Errorf("the message does not include the path %q: %v", falta, err)
	}
}

func TestScanIntervalo(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	cfg, err := Cargar(escribirYAML(t, "raices: ["+raiz+"]\n"))
	if err != nil || cfg.ScanIntervalo != 6*time.Hour {
		t.Fatalf("default: %v, %v", cfg, err)
	}
	cfg, err = Cargar(escribirYAML(t, "raices: ["+raiz+"]\nscan.intervalo: 30m\n"))
	if err != nil || cfg.ScanIntervalo != 30*time.Minute {
		t.Fatalf("configured: %v, %v", cfg, err)
	}
}

func TestCacheMaxSegmentos(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	cargar := func(v string) (*Config, error) {
		return Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\ncache.max_segmentos: "+v+"\n"))
	}
	if cfg, err := cargar("500MB"); err != nil || cfg.CacheSegmentosMax != 500<<20 {
		t.Fatalf("500MB: %v %+v", err, cfg)
	}
	for _, malo := range []string{"50MB", "abc", "-2GB"} {
		if _, err := cargar(malo); err == nil {
			t.Errorf("%q should fail", malo)
		}
	}
}

func TestOptimizar(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	cfg, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\n"))
	if err != nil || cfg.OptimizarMax != 20<<30 || !cfg.OptimizarAuto {
		t.Fatalf("default values: %v %+v", err, cfg)
	}
	cfg, err = Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\noptimizar.max: 5GB\noptimizar.auto: false\n"))
	if err != nil || cfg.OptimizarMax != 5<<30 || cfg.OptimizarAuto {
		t.Fatalf("configured: %v %+v", err, cfg)
	}
	if _, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\noptimizar.max: abc\n")); err == nil {
		t.Error("invalid optimizar.max should fail")
	}
}

func TestRadarrSonarrYAML(t *testing.T) {
	limpiarEntorno(t)
	r := t.TempDir()
	cfg, err := Cargar(escribirYAML(t, `raices: ["`+r+`"]
radarr.url: "http://radarr:7878"
radarr.api_key: rk
radarr.perfil_calidad: HD
radarr.carpeta_raiz: /peliculas
sonarr.url: "https://sonarr:8989"
sonarr.api_key: sk
sonarr.perfil_calidad: SD
sonarr.carpeta_raiz: /series
`))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{cfg.RadarrURL, cfg.RadarrClave, cfg.RadarrPerfil, cfg.RadarrRaiz,
		cfg.SonarrURL, cfg.SonarrClave, cfg.SonarrPerfil, cfg.SonarrRaiz}
	want := []string{"http://radarr:7878", "rk", "HD", "/peliculas",
		"https://sonarr:8989", "sk", "SD", "/series"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("field %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestRadarrSonarrValidacion(t *testing.T) {
	limpiarEntorno(t)
	r := t.TempDir()
	casos := []struct {
		nombre, url, clave string
		ok                 bool
	}{
		{"a empty", "", "", true},
		{"b url without key", "http://h:1", "", false},
		{"c key without url", "", "k", false},
		{"d ftp scheme", "ftp://h:1", "k", false},
		{"e no host", "http://", "k", false},
		{"f valid https", "https://h:1", "k", true},
	}
	for _, srv := range []string{"radarr", "sonarr"} {
		for _, c := range casos {
			yaml := "raices: [\"" + r + "\"]\n" + srv + ".url: \"" + c.url + "\"\n" + srv + ".api_key: \"" + c.clave + "\"\n"
			_, err := Cargar(escribirYAML(t, yaml))
			if (err == nil) != c.ok {
				t.Errorf("%s %s: error = %v", srv, c.nombre, err)
			}
			if err != nil && (!strings.Contains(err.Error(), "invalid configuration:") || !strings.Contains(err.Error(), srv+".")) {
				t.Errorf("%s %s: message without service or prefix: %v", srv, c.nombre, err)
			}
		}
	}
}

func TestRadarrSonarrEntorno(t *testing.T) {
	limpiarEntorno(t)
	r := t.TempDir()
	t.Setenv("MAKU_RADARR_URL", "http://env-r:1")
	t.Setenv("MAKU_RADARR_API_KEY", "er")
	t.Setenv("MAKU_SONARR_URL", "http://env-s:1")
	t.Setenv("MAKU_SONARR_API_KEY", "es")
	cfg, err := Cargar(escribirYAML(t, `raices: ["`+r+`"]
radarr.url: "http://yaml:1"
radarr.api_key: yr
sonarr.url: "http://yaml:2"
sonarr.api_key: ys
`))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RadarrURL != "http://env-r:1" || cfg.RadarrClave != "er" ||
		cfg.SonarrURL != "http://env-s:1" || cfg.SonarrClave != "es" {
		t.Errorf("the environment does not override the YAML: %+v", cfg)
	}
}

func TestTMDBConfig(t *testing.T) {
	limpiarEntorno(t)
	r := t.TempDir()
	cfg, err := Cargar(escribirYAML(t, "raices: [\""+r+"\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TMDBClave != "" || cfg.TMDBIdioma != "es-MX" {
		t.Fatalf("unexpected default: %q %q", cfg.TMDBClave, cfg.TMDBIdioma)
	}
	cfg, err = Cargar(escribirYAML(t, "raices: [\""+r+"\"]\ntmdb.api_key: abc123\ntmdb.idioma: en-US\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TMDBClave != "abc123" || cfg.TMDBIdioma != "en-US" {
		t.Fatalf("not loaded: %q %q", cfg.TMDBClave, cfg.TMDBIdioma)
	}
}

// A malformed list is reported as a syntax error, not as an unknown key.
func TestYAMLListaSinCerrar(t *testing.T) {
	var c Config
	err := interpretarYAML([]byte("raices: [\n"), &c)
	if err == nil || !strings.Contains(err.Error(), "syntax error") || strings.Contains(err.Error(), "unknown key") {
		t.Fatalf("err = %v, want a syntax error", err)
	}
}
