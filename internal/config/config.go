// Package config carga la configuración de maku desde un archivo YAML opcional
// y variables de entorno MAKU_*, que tienen prioridad sobre el archivo.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// EscucharPorDefecto es la dirección de escucha si no se configura otra.
// Nunca debe ser 0.0.0.0.
const EscucharPorDefecto = "127.0.0.1:8097"

// Errores base para poder comprobarlos con errors.Is.
var (
	ErrSinRaices     = errors.New("no hay ninguna raíz de biblioteca configurada")
	ErrRaizNoExiste  = errors.New("la raíz de biblioteca no existe")
	ErrRaizNoCarpeta = errors.New("la raíz de biblioteca no es una carpeta")
)

// Config es la configuración completa del servicio.
type Config struct {
	Raices   []string `yaml:"raices"`
	Escuchar []string `yaml:"escuchar"`
	FFmpeg   string   `yaml:"ffmpeg"`
	FFprobe  string   `yaml:"ffprobe"`
	DirDatos string   `yaml:"dir_datos"`
	DirCache string   `yaml:"dir_cache"`

	// PasswordHash es el hash bcrypt de la contraseña única (auth.password_hash).
	PasswordHash string `yaml:"auth.password_hash"`

	// Límites (arquitectura §8).
	MaxSesiones         int           `yaml:"max_sesiones"`
	MaxTrabajosFondo    int           `yaml:"max_trabajos_fondo"`
	SesionInactiva      time.Duration `yaml:"sesion_inactiva"`
	CacheSegmentosMax   int64         `yaml:"cache_segmentos_max"`
	CacheOptimizadosMax int64         `yaml:"cache_optimizados_max"`
	NiceReproduccion    int           `yaml:"nice_reproduccion"`
	NiceFondo           int           `yaml:"nice_fondo"`
	HilosAudio          int           `yaml:"hilos_audio"`

	// ScanIntervalo es cada cuánto se reescanea la biblioteca (scan.intervalo); 0 lo desactiva.
	ScanIntervalo time.Duration `yaml:"scan.intervalo"`

	// ScanToken (scan.token) permite a Sonarr/Radarr llamar a POST /api/scan sin sesión; vacío lo desactiva.
	ScanToken string `yaml:"scan.token"`

	// OptimizarMax es el tope de la caché de vídeos optimizados (optimizar.max); OptimizarAuto activa la generación automática (uso en M-23b).
	OptimizarMax  int64 `yaml:"optimizar.max"`
	OptimizarAuto bool  `yaml:"optimizar.auto"`

	// TMDBClave (tmdb.api_key, API Key v3) activa metadatos y pósters; vacía los desactiva. TMDBIdioma es el idioma preferido.
	TMDBClave  string `yaml:"tmdb.api_key"`
	TMDBIdioma string `yaml:"tmdb.idioma"`

	// Acceso a Radarr y Sonarr; todo vacío desactiva la integración. Perfil y raíz son opcionales.
	RadarrURL    string `yaml:"radarr.url"`
	RadarrClave  string `yaml:"radarr.api_key"`
	RadarrPerfil string `yaml:"radarr.perfil_calidad"`
	RadarrRaiz   string `yaml:"radarr.carpeta_raiz"`
	SonarrURL    string `yaml:"sonarr.url"`
	SonarrClave  string `yaml:"sonarr.api_key"`
	SonarrPerfil string `yaml:"sonarr.perfil_calidad"`
	SonarrRaiz   string `yaml:"sonarr.carpeta_raiz"`
}

// ScanTokenMinimo es la longitud mínima de scan.token.
const ScanTokenMinimo = 16

const gib = int64(1) << 30

// porDefecto devuelve la configuración con los valores de arquitectura §8.
func porDefecto() Config {
	return Config{
		Escuchar:            []string{EscucharPorDefecto},
		FFmpeg:              "ffmpeg",
		FFprobe:             "ffprobe",
		DirDatos:            "/var/lib/maku",
		DirCache:            "/var/cache/maku",
		MaxSesiones:         2,
		MaxTrabajosFondo:    1,
		SesionInactiva:      60 * time.Second,
		CacheSegmentosMax:   2 * gib,
		OptimizarMax:        20 * gib,
		OptimizarAuto:       true,
		CacheOptimizadosMax: 10 * gib,
		NiceReproduccion:    5,
		NiceFondo:           19,
		HilosAudio:          1,
		ScanIntervalo:       6 * time.Hour,
		TMDBIdioma:          "es-MX",
	}
}

// Cargar lee el YAML de ruta (si no está vacía), aplica las variables MAKU_*,
// rellena los valores por defecto y valida el resultado.
func Cargar(ruta string) (*Config, error) {
	cfg := porDefecto()

	if ruta != "" {
		datos, err := os.ReadFile(ruta)
		if err != nil {
			return nil, fmt.Errorf("leyendo el archivo de configuración %q: %w", ruta, err)
		}
		if err := interpretarYAML(datos, &cfg); err != nil {
			return nil, fmt.Errorf("interpretando el archivo de configuración %q: %w", ruta, err)
		}
	}

	if err := aplicarEntorno(&cfg); err != nil {
		return nil, err
	}

	if len(cfg.Escuchar) == 0 {
		cfg.Escuchar = []string{EscucharPorDefecto}
	}

	if err := cfg.validar(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// validar comprueba que haya raíces y que existan.
func (c *Config) validar() error {
	if c.ScanToken != "" && len(c.ScanToken) < ScanTokenMinimo {
		return fmt.Errorf("configuración no válida: scan.token debe tener al menos %d caracteres (genera uno con «openssl rand -hex 24»)", ScanTokenMinimo)
	}
	if err := validarServicio("radarr", c.RadarrURL, c.RadarrClave); err != nil {
		return err
	}
	if err := validarServicio("sonarr", c.SonarrURL, c.SonarrClave); err != nil {
		return err
	}
	if c.CacheSegmentosMax < CacheSegmentosMinimo {
		return fmt.Errorf("configuración no válida: cache.max_segmentos debe ser al menos 100MB (es %d bytes)", c.CacheSegmentosMax)
	}
	if len(c.Raices) == 0 {
		return fmt.Errorf("configuración no válida: %w", ErrSinRaices)
	}
	for _, r := range c.Raices {
		info, err := os.Stat(r)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("configuración no válida: %w: %s", ErrRaizNoExiste, r)
			}
			return fmt.Errorf("comprobando la raíz de biblioteca %q: %w", r, err)
		}
		if !info.IsDir() {
			return fmt.Errorf("configuración no válida: %w: %s", ErrRaizNoCarpeta, r)
		}
	}
	return nil
}

// validarServicio comprueba que url y api_key de un servicio vayan juntas y que la url sea http(s) con host.
func validarServicio(nombre, direccion, clave string) error {
	if direccion == "" && clave == "" {
		return nil
	}
	if direccion == "" {
		return fmt.Errorf("configuración no válida: %s.api_key requiere %s.url", nombre, nombre)
	}
	if clave == "" {
		return fmt.Errorf("configuración no válida: %s.url requiere %s.api_key", nombre, nombre)
	}
	u, err := url.Parse(direccion)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("configuración no válida: %s.url debe ser una dirección http o https con host (es %q)", nombre, direccion)
	}
	return nil
}

// CacheSegmentosMinimo es el tope mínimo aceptado para la caché de segmentos (100 MB).
const CacheSegmentosMinimo = 100 << 20

// parseTamano convierte "2GB", "500MB", "1.5GB", "512KB" o bytes sin sufijo en bytes.
func parseTamano(s string) (int64, error) {
	t := strings.ToUpper(strings.TrimSpace(s))
	mult := int64(1)
	for suf, m := range map[string]int64{"KB": 1 << 10, "MB": 1 << 20, "GB": 1 << 30, "TB": 1 << 40} {
		if strings.HasSuffix(t, suf) {
			t, mult = strings.TrimSpace(strings.TrimSuffix(t, suf)), m
			break
		}
	}
	f, err := strconv.ParseFloat(t, 64)
	if err != nil || f <= 0 {
		return 0, fmt.Errorf("tamaño no válido (use p. ej. 2GB o 500MB)")
	}
	return int64(f * float64(mult)), nil
}

// quitarComentario elimina un comentario "#" final fuera de comillas.
func quitarComentario(s string) string {
	var comilla rune
	for i, r := range s {
		switch {
		case comilla != 0:
			if r == comilla {
				comilla = 0
			}
		case r == '"' || r == '\'':
			comilla = r
		case r == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return strings.TrimSpace(s[:i])
		}
	}
	return strings.TrimSpace(s)
}

// sinComillas quita un par de comillas simples o dobles que rodee al valor.
func sinComillas(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		if s[0] == '"' {
			if u, err := strconv.Unquote(s); err == nil {
				return u
			}
		}
		return s[1 : len(s)-1]
	}
	return s
}

// interpretarYAML lee el subconjunto de YAML que usa maku: pares clave: valor,
// listas en línea ([a, b]) y listas en bloque (- a), con comentarios.
func interpretarYAML(datos []byte, c *Config) error {
	var claveBloque string
	enBloque := map[string][]string{}

	for n, linea := range strings.Split(string(datos), "\n") {
		linea = strings.TrimRight(linea, "\r")
		t := strings.TrimSpace(linea)
		if t == "" || strings.HasPrefix(t, "#") {
			continue
		}
		if t == "-" || strings.HasPrefix(t, "- ") {
			if claveBloque == "" {
				return fmt.Errorf("línea %d: elemento de lista sin clave", n+1)
			}
			item := sinComillas(quitarComentario(strings.TrimPrefix(t, "-")))
			if item != "" {
				enBloque[claveBloque] = append(enBloque[claveBloque], item)
			}
			continue
		}
		clave, valor, ok := strings.Cut(t, ":")
		if !ok {
			return fmt.Errorf("línea %d: se esperaba «clave: valor»", n+1)
		}
		clave = strings.TrimSpace(clave)
		valor = quitarComentario(valor)
		if valor == "" {
			claveBloque = clave
			enBloque[clave] = []string{}
			continue
		}
		claveBloque = ""
		if strings.HasPrefix(valor, "[") && strings.HasSuffix(valor, "]") {
			var items []string
			for _, p := range strings.Split(valor[1:len(valor)-1], ",") {
				if p = sinComillas(p); p != "" {
					items = append(items, p)
				}
			}
			if err := asignarLista(c, clave, items); err != nil {
				return fmt.Errorf("línea %d: %w", n+1, err)
			}
			continue
		}
		if err := asignarEscalar(c, clave, sinComillas(valor)); err != nil {
			return fmt.Errorf("línea %d: %w", n+1, err)
		}
	}
	for clave, items := range enBloque {
		if err := asignarLista(c, clave, items); err != nil {
			return err
		}
	}
	return nil
}

func asignarLista(c *Config, clave string, items []string) error {
	switch clave {
	case "raices":
		c.Raices = items
	case "escuchar":
		c.Escuchar = items
	default:
		return fmt.Errorf("la clave %q no es una lista conocida", clave)
	}
	return nil
}

func asignarEscalar(c *Config, clave, v string) error {
	cadenas := map[string]*string{
		"ffmpeg": &c.FFmpeg, "ffprobe": &c.FFprobe,
		"dir_datos": &c.DirDatos, "dir_cache": &c.DirCache,
		"auth.password_hash": &c.PasswordHash, "scan.token": &c.ScanToken,
		"tmdb.api_key": &c.TMDBClave, "tmdb.idioma": &c.TMDBIdioma,
		"radarr.url": &c.RadarrURL, "radarr.api_key": &c.RadarrClave,
		"radarr.perfil_calidad": &c.RadarrPerfil, "radarr.carpeta_raiz": &c.RadarrRaiz,
		"sonarr.url": &c.SonarrURL, "sonarr.api_key": &c.SonarrClave,
		"sonarr.perfil_calidad": &c.SonarrPerfil, "sonarr.carpeta_raiz": &c.SonarrRaiz,
	}
	enteros := map[string]*int{
		"max_sesiones": &c.MaxSesiones, "max_trabajos_fondo": &c.MaxTrabajosFondo,
		"nice_reproduccion": &c.NiceReproduccion, "nice_fondo": &c.NiceFondo,
		"hilos_audio": &c.HilosAudio,
	}
	grandes := map[string]*int64{
		"cache_segmentos_max":   &c.CacheSegmentosMax,
		"cache_optimizados_max": &c.CacheOptimizadosMax,
	}
	switch {
	case cadenas[clave] != nil:
		*cadenas[clave] = v
	case enteros[clave] != nil:
		n, err := strconv.Atoi(v)
		if err != nil {
			return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
		}
		*enteros[clave] = n
	case grandes[clave] != nil:
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
		}
		*grandes[clave] = n
	case clave == "optimizar.auto":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
		}
		c.OptimizarAuto = b
	case clave == "optimizar.max":
		n, err := parseTamano(v)
		if err != nil {
			return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
		}
		c.OptimizarMax = n
	case clave == "cache.max_segmentos":
		n, err := parseTamano(v)
		if err != nil {
			return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
		}
		c.CacheSegmentosMax = n
	case clave == "sesion_inactiva" || clave == "scan.intervalo":
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
		}
		if clave == "scan.intervalo" {
			c.ScanIntervalo = d
		} else {
			c.SesionInactiva = d
		}
	default:
		return fmt.Errorf("clave desconocida %q", clave)
	}
	return nil
}

// lista separa un valor por comas, descartando elementos vacíos.
func lista(v string) []string {
	var res []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			res = append(res, p)
		}
	}
	return res
}

func aplicarEntorno(c *Config) error {
	cadenas := map[string]*string{
		"MAKU_FFMPEG":    &c.FFmpeg,
		"MAKU_FFPROBE":   &c.FFprobe,
		"MAKU_DIR_DATOS": &c.DirDatos,
		"MAKU_DIR_CACHE": &c.DirCache,

		"MAKU_RADARR_URL": &c.RadarrURL, "MAKU_RADARR_API_KEY": &c.RadarrClave,
		"MAKU_SONARR_URL": &c.SonarrURL, "MAKU_SONARR_API_KEY": &c.SonarrClave,
	}
	for clave, dst := range cadenas {
		if v, ok := os.LookupEnv(clave); ok && v != "" {
			*dst = v
		}
	}

	if v, ok := os.LookupEnv("MAKU_RAICES"); ok && v != "" {
		c.Raices = lista(v)
	}
	if v, ok := os.LookupEnv("MAKU_ESCUCHAR"); ok && v != "" {
		c.Escuchar = lista(v)
	}

	enteros := map[string]*int{
		"MAKU_MAX_SESIONES":       &c.MaxSesiones,
		"MAKU_MAX_TRABAJOS_FONDO": &c.MaxTrabajosFondo,
		"MAKU_NICE_REPRODUCCION":  &c.NiceReproduccion,
		"MAKU_NICE_FONDO":         &c.NiceFondo,
		"MAKU_HILOS_AUDIO":        &c.HilosAudio,
	}
	for clave, dst := range enteros {
		if v, ok := os.LookupEnv(clave); ok && v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
			}
			*dst = n
		}
	}

	grandes := map[string]*int64{
		"MAKU_CACHE_SEGMENTOS_MAX":   &c.CacheSegmentosMax,
		"MAKU_CACHE_OPTIMIZADOS_MAX": &c.CacheOptimizadosMax,
	}
	for clave, dst := range grandes {
		if v, ok := os.LookupEnv(clave); ok && v != "" {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return fmt.Errorf("valor no válido en %s=%q: %w", clave, v, err)
			}
			*dst = n
		}
	}

	if v, ok := os.LookupEnv("MAKU_SESION_INACTIVA"); ok && v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return fmt.Errorf("valor no válido en MAKU_SESION_INACTIVA=%q: %w", v, err)
		}
		c.SesionInactiva = d
	}
	return nil
}
