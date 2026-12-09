// Command maku is a self-hosted media library server.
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
	"os/exec"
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

// topeApagado is the longest shutdown waits for in-flight requests.
const topeApagado = 10 * time.Second

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "maku:", err)
		os.Exit(1)
	}
}

// version is set at release time with -ldflags "-X main.version=X.Y.Z".
var version = "dev"

// run starts the server and blocks until SIGINT/SIGTERM or until ctx ends.
func run(ctx context.Context, args []string) error {
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version" || args[0] == "-version") {
		fmt.Fprintln(os.Stdout, "maku", version)
		return nil
	}
	if len(args) > 0 && args[0] == "passwd" {
		return passwd(args[1:], os.Stdin, os.Stderr)
	}
	if len(args) > 0 && args[0] == "cuenta" {
		return cuenta(args[1:], os.Stdin, os.Stderr)
	}
	return ejecutar(ctx, args, nil)
}

// cargarConfig parses the flags and loads the configuration. --escuchar
// takes precedence over the file and over MAKU_ESCUCHAR.
func cargarConfig(args []string) (*config.Config, error) {
	fs := flag.NewFlagSet("maku", flag.ContinueOnError)
	ruta := fs.String("config", "", "path to the YAML configuration file")
	escuchar := fs.String("escuchar", "", "comma-separated listen addresses")
	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("parsing arguments: %w", err)
	}

	cfg, err := config.Cargar(*ruta)
	if err != nil {
		if *ruta == "" && errors.Is(err, config.ErrSinRaices) {
			return nil, fmt.Errorf("loading configuration: %w (pass --config <file> or set MAKU_RAICES)", err)
		}
		return nil, fmt.Errorf("loading configuration: %w", err)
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

// comprobarHerramientas fails fast when the configured ffmpeg or ffprobe cannot be found or
// executed, instead of letting scans and playback fail later without a clear cause.
func comprobarHerramientas(cfg *config.Config) error {
	for _, h := range []struct{ nombre, ruta, clave string }{
		{"ffmpeg", cfg.FFmpeg, "ffmpeg"},
		{"ffprobe", cfg.FFprobe, "ffprobe"},
	} {
		if _, err := exec.LookPath(h.ruta); err != nil {
			return fmt.Errorf("%s not found or not executable (%q): install ffmpeg or set %q in the configuration file (or MAKU_%s): %w",
				h.nombre, h.ruta, h.clave, strings.ToUpper(h.clave), err)
		}
	}
	return nil
}

// ejecutar is run with an optional hook that receives the actual addresses
// once the listeners are open and the signals registered.
func ejecutar(ctx context.Context, args []string, listo func([]net.Addr)) error {
	cfg, err := cargarConfig(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if err := comprobarHerramientas(cfg); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	// Packages without their own logger (e.g. errorPagina in web) use the default one.
	slog.SetDefault(logger)

	if err := os.MkdirAll(cfg.DirDatos, 0o750); err != nil {
		return fmt.Errorf("creating data directory %q: %w", cfg.DirDatos, err)
	}
	st, err := store.Abrir(filepath.Join(cfg.DirDatos, "maku.db"))
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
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
			return fmt.Errorf("listening on %q: %w", dir, err)
		}
		listeners = append(listeners, l)
		logger.Info("listening", "direccion", l.Addr().String())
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
		return fmt.Errorf("loading HMAC key: %w", err)
	}
	// The admin account is seeded before the scan or any other goroutine that writes to
	// the database starts, so the first start after an upgrade does not contend for the lock.
	autenticacion := auth.Nuevo(cfg.PasswordHash, st)
	if err := autenticacion.Sembrar(); err != nil {
		logger.Error("seeding admin account", "error", err)
		cerrar()
		return fmt.Errorf("seeding admin account: %w", err)
	}
	if aviso, err := avisoSinAcceso(st); err != nil {
		logger.Error("checking accounts", "error", err)
	} else if aviso != "" {
		logger.Warn(aviso)
	}
	esc := scan.NuevoServicio(st, cfg.Raices, cfg.FFprobe, logger)
	cola := optim.Nueva(optim.Opciones{Ejecutor: ffrun.New(ffrun.DefaultConfig()), FFmpeg: cfg.FFmpeg, FFprobe: cfg.FFprobe, Dir: filepath.Join(cfg.DirCache, "optim"), Tope: cfg.OptimizarMax, Logger: logger})
	if cfg.OptimizarAuto {
		// Needs the streams: queued when the quick preparation phase finishes.
		esc.TrasPreparar(func(ctx context.Context) {
			if err := scan.EncolarOptimizables(ctx, st, cola); err != nil {
				logger.Error("queueing optimizable videos", "error", err)
			}
		})
	}
	dirImg := filepath.Join(cfg.DirDatos, "img")
	var tmdb *meta.Cliente
	if cfg.TMDBClave != "" {
		// Only needs the titles: runs right after the tree walk, in parallel with preparation.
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
	// The scan is cancelled and awaited first; the store closes afterwards (earlier defer).
	defer func() { cancelarEsc(); esc.Esperar() }()
	esc.Pedir()
	if cfg.ScanIntervalo > 0 {
		go repetirEscaneo(ctxEsc, cfg.ScanIntervalo, esc.Pedir)
	}
	// The optimization queue stops with ctxEsc.
	cola.Iniciar(ctxEsc)

	gestor, err := session.NuevoGestor(st, ffrun.New(ffrun.DefaultConfig()), cfg.FFmpeg, cfg.FFprobe, filepath.Join(cfg.DirCache, "seg"), session.Opciones{TopeCache: cfg.CacheSegmentosMax, Optim: cola})
	if err != nil {
		// Without a manager HLS playback answers 503, but the rest of the server keeps running.
		logger.Error("no session manager: HLS playback will be unavailable", "error", err)
		gestor = nil
	} else {
		// Closed (kills ffmpeg) before the store, which closes in the earlier defer.
		defer gestor.Cerrar()
		go repetirEscaneo(ctxEsc, 15*time.Second, gestor.Limpiar)
	}
	h := web.NuevoRouter(web.Deps{Logger: logger, Auth: autenticacion, Store: st, Raices: cfg.Raices, ClaveHMAC: clave, PedirEscaneo: esc.Pedir, TokenEscaneo: cfg.ScanToken, Sesiones: gestor, Subs: &opsSubs, Optim: cola, DirImg: dirImg, TMDB: tmdb, Solicitudes: solicitudes,
		Admin: &web.AdminDeps{EstadoEscaneo: esc.Estado, FFmpeg: cfg.FFmpeg, Escuchar: cfg.Escuchar, DirCache: cfg.DirCache, DirDatos: cfg.DirDatos,
			TopeSegmentos: cfg.CacheSegmentosMax, OptimTope: cfg.OptimizarMax, OptimAuto: cfg.OptimizarAuto, TMDBActivo: cfg.TMDBClave != ""}})
	return servir(ctx, h, listeners, logger)
}

// avisoSinAcceso returns the startup warning if nobody can log in because there is no active account.
// auth.password_hash only seeds the admin account when the database has no accounts (this runs
// after Sembrar), so an empty value is no reason to warn when accounts already exist.
func avisoSinAcceso(st *store.Store) (string, error) {
	cuentas, err := st.ListarCuentas()
	if err != nil {
		return "", fmt.Errorf("listing accounts: %w", err)
	}
	for _, c := range cuentas {
		if c.Activa {
			return "", nil
		}
	}
	return "there is no active account: all logins will be rejected (create one with \"maku cuenta crear <username> --admin\")", nil
}

// construirSolicitudes creates the requests service. Without a TMDB client it returns nil
// and warns; Radarr and Sonarr are only built with url and api_key, and are not contacted.
func construirSolicitudes(cfg *config.Config, st *store.Store, tmdb *meta.Cliente, logger *slog.Logger) *solicitud.Servicio {
	if tmdb == nil {
		logger.Warn("requests are disabled: TMDB is not configured")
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

// encadenarDisponibles runs previa and then, if there is a requests service,
// marks the ones that have already arrived as available; a failure is logged, not propagated.
func encadenarDisponibles(previa func(context.Context), sol *solicitud.Servicio, logger *slog.Logger) func(context.Context) {
	return func(ctx context.Context) {
		previa(ctx)
		if sol == nil {
			return
		}
		if _, err := sol.MarcarDisponibles(ctx); err != nil {
			logger.Error("marking requests as available", "error", err)
		}
	}
}

// servir serves h on all listeners at once, one http.Server per listener,
// and when ctx is cancelled shuts down gracefully with a topeApagado timeout.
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
		logger.Info("shutting down server")
	case err := <-errc:
		recibidos++
		if !errors.Is(err, http.ErrServerClosed) {
			resultado = fmt.Errorf("serving HTTP: %w", err)
		}
	}

	ctxApagado, cancelar := context.WithTimeout(context.WithoutCancel(ctx), topeApagado)
	defer cancelar()
	for _, srv := range servidores {
		if err := srv.Shutdown(ctxApagado); err != nil && resultado == nil {
			resultado = fmt.Errorf("shutting down server: %w", err)
		}
	}
	for ; recibidos < len(listeners); recibidos++ {
		<-errc
	}
	return resultado
}

// repetirEscaneo calls pedir every intervalo until ctx ends.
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
