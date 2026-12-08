// Comando maku: servidor de biblioteca multimedia.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/PMolina00/maku/internal/arr"
	"github.com/PMolina00/maku/internal/auth"
	"github.com/PMolina00/maku/internal/config"
	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/scan"
	"github.com/PMolina00/maku/internal/session"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
	"github.com/PMolina00/maku/internal/web"
)

// topeApagado es el tiempo máximo que se espera a las peticiones en curso.
const topeApagado = 10 * time.Second

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "maku:", err)
		os.Exit(1)
	}
}

// run arranca el servidor y bloquea hasta SIGINT/SIGTERM o hasta que ctx termine.
func run(ctx context.Context, args []string) error {
	if len(args) > 0 && args[0] == "passwd" {
		return passwd(args[1:], os.Stdin, os.Stderr)
	}
	if len(args) > 0 && args[0] == "cuenta" {
		return cuenta(args[1:], os.Stdin, os.Stderr)
	}
	return ejecutar(ctx, args, nil)
}

// cargarConfig interpreta los flags y carga la configuración. --escuchar
// prevalece sobre el archivo y sobre MAKU_ESCUCHAR.
func cargarConfig(args []string) (*config.Config, error) {
	fs := flag.NewFlagSet("maku", flag.ContinueOnError)
	ruta := fs.String("config", "", "ruta del archivo de configuración YAML")
	escuchar := fs.String("escuchar", "", "direcciones de escucha separadas por comas")
	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("interpretando los argumentos: %w", err)
	}

	cfg, err := config.Cargar(*ruta)
	if err != nil {
		return nil, fmt.Errorf("cargando la configuración: %w", err)
	}

	if *escuchar != "" {
		var dirs []string
		for _, d := range strings.Split(*escuchar, ",") {
			if d = strings.TrimSpace(d); d != "" {
				dirs = append(dirs, d)
			}
		}
		if len(dirs) > 0 {
			cfg.Escuchar = dirs
		}
	}
	return cfg, nil
}

// ejecutar es run con un gancho opcional que recibe las direcciones reales
// una vez abiertos los listeners y registradas las señales.
func ejecutar(ctx context.Context, args []string, listo func([]net.Addr)) error {
	cfg, err := cargarConfig(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	// Los paquetes sin logger propio (p. ej. errorPagina en web) usan el predeterminado.
	slog.SetDefault(logger)

	if err := os.MkdirAll(cfg.DirDatos, 0o750); err != nil {
		return fmt.Errorf("creando el directorio de datos %q: %w", cfg.DirDatos, err)
	}
	st, err := store.Abrir(filepath.Join(cfg.DirDatos, "maku.db"))
	if err != nil {
		return fmt.Errorf("abriendo la base de datos: %w", err)
	}
	defer st.Cerrar()

	var listeners []net.Listener
	cerrar := func() {
		for _, l := range listeners {
			_ = l.Close()
		}
	}
	var lc net.ListenConfig
	for _, dir := range cfg.Escuchar {
		l, err := lc.Listen(ctx, "tcp", dir)
		if err != nil {
			cerrar()
			return fmt.Errorf("escuchando en %q: %w", dir, err)
		}
		listeners = append(listeners, l)
		logger.Info("escuchando", "direccion", l.Addr().String())
	}

	if listo != nil {
		addrs := make([]net.Addr, len(listeners))
		for i, l := range listeners {
			addrs[i] = l.Addr()
		}
		listo(addrs)
	}

	clave, err := auth.CargarOCrearClave(cfg.DirDatos)
	if err != nil {
		cerrar()
		return fmt.Errorf("cargando la clave HMAC: %w", err)
	}
	// La cuenta admin se siembra antes de arrancar el escaneo o cualquier otra goroutine que
	// escriba en la base: así el primer arranque tras actualizar no compite por el bloqueo.
	autenticacion := auth.Nuevo(cfg.PasswordHash, st)
	if err := autenticacion.Sembrar(); err != nil {
		logger.Error("sembrando la cuenta admin", "error", err)
		cerrar()
		return fmt.Errorf("sembrando la cuenta admin: %w", err)
	}
	if aviso, err := avisoSinAcceso(st); err != nil {
		logger.Error("comprobando las cuentas", "error", err)
	} else if aviso != "" {
		logger.Warn(aviso)
	}
	esc := scan.NuevoServicio(st, cfg.Raices, cfg.FFprobe, logger)
	cola := optim.Nueva(optim.Opciones{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: cfg.FFmpeg, FFprobe: cfg.FFprobe, Dir: filepath.Join(cfg.DirCache, "optim"), Tope: cfg.OptimizarMax, Logger: logger})
	if cfg.OptimizarAuto {
		// Necesita los streams: se encola al terminar la fase rápida de preparación.
		esc.TrasPreparar(func(ctx context.Context) {
			if err := scan.EncolarOptimizables(ctx, st, cola); err != nil {
				logger.Error("encolar vídeos optimizables", "error", err)
			}
		})
	}
	dirImg := filepath.Join(cfg.DirDatos, "img")
	var tmdb *meta.Cliente
	if cfg.TMDBClave != "" {
		// Solo necesita los títulos: corre justo tras recorrer el árbol, en paralelo con la preparación.
		tmdb = meta.Nuevo(cfg.TMDBClave, cfg.TMDBIdioma)
	}
	solicitudes := construirSolicitudes(cfg, st, tmdb, logger)
	if tmdb != nil {
		identificar := func(ctx context.Context) { meta.Identificar(ctx, st, tmdb, dirImg, logger) }
		esc.TrasEscanear(encadenarDisponibles(identificar, solicitudes, logger))
	}
	opsSubs := scan.OpcionesSubs{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: cfg.FFmpeg, Dir: filepath.Join(cfg.DirCache, "subs")}
	esc.ConSubs(opsSubs)
	ctxEsc, cancelarEsc := context.WithCancel(ctx)
	esc.Iniciar(ctxEsc)
	// Primero se cancela y espera al escaneo; el store se cierra después (defer anterior).
	defer func() { cancelarEsc(); esc.Esperar() }()
	esc.Pedir()
	if cfg.ScanIntervalo > 0 {
		go repetirEscaneo(ctxEsc, cfg.ScanIntervalo, esc.Pedir)
	}
	// La cola de optimización se detiene con ctxEsc.
	cola.Iniciar(ctxEsc)

	gestor, err := session.NuevoGestor(st, ffrun.New(ffrun.DefaultConfig()), cfg.FFmpeg, cfg.FFprobe, filepath.Join(cfg.DirCache, "seg"), session.Opciones{TopeCache: cfg.CacheSegmentosMax, Optim: cola})
	if err != nil {
		// Sin gestor la reproducción HLS responde 503, pero el resto del servidor sigue.
		logger.Error("sin gestor de sesiones: la reproducción HLS no estará disponible", "error", err)
		gestor = nil
	} else {
		// Se cierra (mata ffmpeg) antes que el store, que se cierra en el defer anterior.
		defer gestor.Cerrar()
		go repetirEscaneo(ctxEsc, 15*time.Second, gestor.Limpiar)
	}
	h := web.NuevoRouter(web.Deps{Logger: logger, Auth: autenticacion, Store: st, Raices: cfg.Raices, ClaveHMAC: clave, PedirEscaneo: esc.Pedir, TokenEscaneo: cfg.ScanToken, Sesiones: gestor, Subs: &opsSubs, Optim: cola, DirImg: dirImg, TMDB: tmdb, Solicitudes: solicitudes,
		Admin: &web.AdminDeps{EstadoEscaneo: esc.Estado, FFmpeg: cfg.FFmpeg, Escuchar: cfg.Escuchar, DirCache: cfg.DirCache, DirDatos: cfg.DirDatos,
			TopeSegmentos: cfg.CacheSegmentosMax, OptimTope: cfg.OptimizarMax, OptimAuto: cfg.OptimizarAuto, TMDBActivo: cfg.TMDBClave != ""}})
	return servir(ctx, h, listeners, logger)
}

// avisoSinAcceso devuelve el aviso de arranque si nadie puede entrar porque no hay ninguna cuenta activa.
// auth.password_hash solo sirve para sembrar la cuenta admin cuando la base no tiene cuentas (se llama
// después de Sembrar), así que estar vacío no es motivo de aviso si ya hay cuentas.
func avisoSinAcceso(st *store.Store) (string, error) {
	cuentas, err := st.ListarCuentas()
	if err != nil {
		return "", fmt.Errorf("listando las cuentas: %w", err)
	}
	for _, c := range cuentas {
		if c.Activa {
			return "", nil
		}
	}
	return "no hay ninguna cuenta activa: se rechazarán todos los inicios de sesión (creá una con «maku cuenta crear <usuario> --admin»)", nil
}

// construirSolicitudes crea el servicio de solicitudes. Sin cliente de TMDB devuelve nil
// y avisa; Radarr y Sonarr solo se construyen con url y api_key, y no se contactan.
func construirSolicitudes(cfg *config.Config, st *store.Store, tmdb *meta.Cliente, logger *slog.Logger) *solicitud.Servicio {
	if tmdb == nil {
		logger.Warn("las solicitudes están desactivadas: falta configurar TMDB")
		return nil
	}
	var radarr, sonarr solicitud.Agregador
	if cfg.RadarrURL != "" && cfg.RadarrClave != "" {
		radarr = arr.NuevoRadarr(cfg.RadarrURL, cfg.RadarrClave, cfg.RadarrPerfil, cfg.RadarrRaiz)
	}
	if cfg.SonarrURL != "" && cfg.SonarrClave != "" {
		sonarr = arr.NuevoSonarr(cfg.SonarrURL, cfg.SonarrClave, cfg.SonarrPerfil, cfg.SonarrRaiz)
	}
	return solicitud.Nuevo(st, tmdb, radarr, sonarr).ConLogger(logger)
}

// encadenarDisponibles ejecuta previa y después, si hay servicio de solicitudes,
// marca como disponibles las ya llegadas; un fallo se registra y no se propaga.
func encadenarDisponibles(previa func(context.Context), sol *solicitud.Servicio, logger *slog.Logger) func(context.Context) {
	return func(ctx context.Context) {
		previa(ctx)
		if sol == nil {
			return
		}
		if _, err := sol.MarcarDisponibles(ctx); err != nil {
			logger.Error("marcar solicitudes disponibles", "error", err)
		}
	}
}

// servir sirve h en todos los listeners a la vez, un http.Server por listener,
// y al cancelarse ctx apaga ordenadamente con un tope de topeApagado.
func servir(ctx context.Context, h http.Handler, listeners []net.Listener, logger *slog.Logger) error {
	servidores := make([]*http.Server, len(listeners))
	errc := make(chan error, len(listeners))
	for i, l := range listeners {
		srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second}
		servidores[i] = srv
		go func() { errc <- srv.Serve(l) }()
	}

	var resultado error
	recibidos := 0
	select {
	case <-ctx.Done():
		logger.Info("apagando el servidor")
	case err := <-errc:
		recibidos++
		if !errors.Is(err, http.ErrServerClosed) {
			resultado = fmt.Errorf("sirviendo HTTP: %w", err)
		}
	}

	ctxApagado, cancelar := context.WithTimeout(context.WithoutCancel(ctx), topeApagado)
	defer cancelar()
	for _, srv := range servidores {
		if err := srv.Shutdown(ctxApagado); err != nil && resultado == nil {
			resultado = fmt.Errorf("apagando el servidor: %w", err)
		}
	}
	for ; recibidos < len(listeners); recibidos++ {
		<-errc
	}
	return resultado
}

// repetirEscaneo llama a pedir cada intervalo hasta que ctx termine.
func repetirEscaneo(ctx context.Context, intervalo time.Duration, pedir func()) {
	t := time.NewTicker(intervalo)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			pedir()
		}
	}
}
