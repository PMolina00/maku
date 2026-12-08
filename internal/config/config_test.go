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

// limpiarEntorno deja sin definir todas las variables MAKU_* durante el test.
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
		t.Errorf("raíces inesperadas: %v", cfg.Raices)
	}
	if len(cfg.Escuchar) != 2 || cfg.Escuchar[1] != "127.0.0.2:9001" {
		t.Errorf("escucha inesperada: %v", cfg.Escuchar)
	}
	if cfg.FFmpeg != "/usr/bin/ffmpeg" || cfg.FFprobe != "/usr/bin/ffprobe" ||
		cfg.DirDatos != "/datos" || cfg.DirCache != "/cache" {
		t.Errorf("rutas inesperadas: %+v", cfg)
	}
	if cfg.MaxSesiones != 3 || cfg.SesionInactiva != 30*time.Second {
		t.Errorf("límites inesperados: %d %v", cfg.MaxSesiones, cfg.SesionInactiva)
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
		t.Errorf("la escucha del entorno no pisa al archivo: %v", cfg.Escuchar)
	}
	if len(cfg.Raices) != 1 || cfg.Raices[0] != r2 {
		t.Errorf("las raíces del entorno no pisan al archivo: %v", cfg.Raices)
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
		t.Errorf("binarios por defecto: %q %q", cfg.FFmpeg, cfg.FFprobe)
	}
	if cfg.DirCache != "/var/cache/maku" || cfg.DirDatos == "" {
		t.Errorf("directorios por defecto: %q %q", cfg.DirDatos, cfg.DirCache)
	}
	if cfg.MaxSesiones != 2 || cfg.MaxTrabajosFondo != 1 || cfg.SesionInactiva != 60*time.Second {
		t.Errorf("límites por defecto: %+v", cfg)
	}
	if cfg.CacheSegmentosMax != 2<<30 || cfg.CacheOptimizadosMax != 10<<30 {
		t.Errorf("topes de caché por defecto: %d %d", cfg.CacheSegmentosMax, cfg.CacheOptimizadosMax)
	}
	if cfg.NiceReproduccion != 5 || cfg.NiceFondo != 19 || cfg.HilosAudio != 1 {
		t.Errorf("prioridades por defecto: %+v", cfg)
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
		t.Fatalf("se esperaba una sola dirección, hay %v", cfg.Escuchar)
	}
	host, puerto, err := net.SplitHostPort(cfg.Escuchar[0])
	if err != nil {
		t.Fatal(err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		t.Fatalf("la escucha por defecto no puede ser %q", host)
	}
	if host != "127.0.0.1" {
		t.Errorf("host por defecto = %q, se esperaba 127.0.0.1", host)
	}
	if puerto != "8097" {
		t.Errorf("puerto por defecto = %q, se esperaba 8097", puerto)
	}
}

func TestScanTokenCortoFalla(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	if _, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\nscan.token: corto\n")); err == nil ||
		!strings.Contains(err.Error(), "scan.token") {
		t.Fatalf("se esperaba error por token corto, llegó %v", err)
	}
	cfg, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\nscan.token: 0123456789abcdef\n")) // gitleaks:allow (valor de prueba)
	if err != nil || cfg.ScanToken != "0123456789abcdef" {
		t.Fatalf("token válido: %v", err)
	}
}

func TestErrorSinRaices(t *testing.T) {
	limpiarEntorno(t)
	_, err := Cargar("")
	if !errors.Is(err, ErrSinRaices) {
		t.Fatalf("se esperaba ErrSinRaices, llegó %v", err)
	}
}

// TestEjemploDeDespliegueCarga comprueba que deploy/maku.example.yaml se carga
// con la función real. La raíz del ejemplo no existe en la máquina de pruebas, así que
// se sustituye por una carpeta temporal.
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
		t.Fatalf("cargando deploy/maku.example.yaml: %v", err)
	}
	if len(cfg.Raices) != 1 || cfg.Raices[0] != raiz {
		t.Errorf("raíces = %v, se esperaba [%s]", cfg.Raices, raiz)
	}
	if len(cfg.Escuchar) != 1 || cfg.Escuchar[0] != "127.0.0.1:8097" {
		t.Errorf("escucha = %v, se esperaba [127.0.0.1:8097]", cfg.Escuchar)
	}
	if cfg.DirDatos != "/var/lib/maku" || cfg.DirCache != "/var/cache/maku" {
		t.Errorf("directorios = %q %q", cfg.DirDatos, cfg.DirCache)
	}
	if cfg.PasswordHash != "" {
		t.Errorf("el ejemplo no debe traer hash de contraseña: %q", cfg.PasswordHash)
	}
	for _, srv := range []string{"radarr", "sonarr"} {
		for _, c := range []string{"url", "api_key", "perfil_calidad", "carpeta_raiz"} {
			if !strings.Contains(string(datos), "\n# "+srv+"."+c+": \"") {
				t.Errorf("falta la clave comentada %s.%s", srv, c)
			}
		}
	}
	vacios := []string{cfg.RadarrURL, cfg.RadarrClave, cfg.RadarrPerfil, cfg.RadarrRaiz,
		cfg.SonarrURL, cfg.SonarrClave, cfg.SonarrPerfil, cfg.SonarrRaiz}
	for i, v := range vacios {
		if v != "" {
			t.Errorf("campo Radarr/Sonarr %d = %q, se esperaba vacío", i, v)
		}
	}
}

func TestErrorRaizInexistente(t *testing.T) {
	limpiarEntorno(t)
	falta := filepath.Join(t.TempDir(), "no-existe")
	t.Setenv("MAKU_RAICES", t.TempDir()+","+falta)

	_, err := Cargar("")
	if !errors.Is(err, ErrRaizNoExiste) {
		t.Fatalf("se esperaba ErrRaizNoExiste, llegó %v", err)
	}
	if !strings.Contains(err.Error(), falta) {
		t.Errorf("el mensaje no incluye la ruta %q: %v", falta, err)
	}
}

func TestScanIntervalo(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	cfg, err := Cargar(escribirYAML(t, "raices: ["+raiz+"]\n"))
	if err != nil || cfg.ScanIntervalo != 6*time.Hour {
		t.Fatalf("por defecto: %v, %v", cfg, err)
	}
	cfg, err = Cargar(escribirYAML(t, "raices: ["+raiz+"]\nscan.intervalo: 30m\n"))
	if err != nil || cfg.ScanIntervalo != 30*time.Minute {
		t.Fatalf("configurado: %v, %v", cfg, err)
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
			t.Errorf("%q debería fallar", malo)
		}
	}
}

func TestOptimizar(t *testing.T) {
	limpiarEntorno(t)
	raiz := t.TempDir()
	cfg, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\n"))
	if err != nil || cfg.OptimizarMax != 20<<30 || !cfg.OptimizarAuto {
		t.Fatalf("valores por defecto: %v %+v", err, cfg)
	}
	cfg, err = Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\noptimizar.max: 5GB\noptimizar.auto: false\n"))
	if err != nil || cfg.OptimizarMax != 5<<30 || cfg.OptimizarAuto {
		t.Fatalf("configurado: %v %+v", err, cfg)
	}
	if _, err := Cargar(escribirYAML(t, "raices: [\""+raiz+"\"]\noptimizar.max: abc\n")); err == nil {
		t.Error("optimizar.max inválido debería fallar")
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
			t.Errorf("campo %d = %q, se esperaba %q", i, got[i], want[i])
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
		{"a vacío", "", "", true},
		{"b url sin clave", "http://h:1", "", false},
		{"c clave sin url", "", "k", false},
		{"d esquema ftp", "ftp://h:1", "k", false},
		{"e sin host", "http://", "k", false},
		{"f válido https", "https://h:1", "k", true},
	}
	for _, srv := range []string{"radarr", "sonarr"} {
		for _, c := range casos {
			yaml := "raices: [\"" + r + "\"]\n" + srv + ".url: \"" + c.url + "\"\n" + srv + ".api_key: \"" + c.clave + "\"\n"
			_, err := Cargar(escribirYAML(t, yaml))
			if (err == nil) != c.ok {
				t.Errorf("%s %s: error = %v", srv, c.nombre, err)
			}
			if err != nil && (!strings.Contains(err.Error(), "configuración no válida:") || !strings.Contains(err.Error(), srv+".")) {
				t.Errorf("%s %s: mensaje sin servicio o prefijo: %v", srv, c.nombre, err)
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
		t.Errorf("el entorno no pisa al YAML: %+v", cfg)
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
		t.Fatalf("por defecto inesperado: %q %q", cfg.TMDBClave, cfg.TMDBIdioma)
	}
	cfg, err = Cargar(escribirYAML(t, "raices: [\""+r+"\"]\ntmdb.api_key: abc123\ntmdb.idioma: en-US\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.TMDBClave != "abc123" || cfg.TMDBIdioma != "en-US" {
		t.Fatalf("no se cargó: %q %q", cfg.TMDBClave, cfg.TMDBIdioma)
	}
}
