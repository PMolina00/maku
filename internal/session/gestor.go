package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/ffrun"
	"github.com/PMolina00/maku/internal/hls"
	"github.com/PMolina00/maku/internal/keyframes"
	"github.com/PMolina00/maku/internal/optim"
	"github.com/PMolina00/maku/internal/playplan"
	"github.com/PMolina00/maku/internal/probe"
	"github.com/PMolina00/maku/internal/store"
)

// ErrRendition is returned when the session does not have the requested rendition.
var ErrRendition = errors.New("no such rendition")

// ErrNoPreparado indicates that the file has no streams yet (it has not been prepared).
var ErrNoPreparado = errors.New("file not prepared")

// Opciones configures the Gestor; zero values take the default.
type Opciones struct {
	Maximo      int              // simultaneous HLS sessions (2)
	Inactividad time.Duration    // idle: the corredores are stopped (60 s)
	Caducidad   time.Duration    // idle: the session is removed (6 h)
	Ahora       func() time.Time // clock (time.Now)
	TopeCache   int64            // maximum bytes of segments on disk; 0 = no purge
	Optim       ColaOptim        // compatible video versions (nil = unused)
}

// ColaOptim is what the gestor needs from the optimization queue (implemented by *optim.Cola).
type ColaOptim interface {
	Estado(fileID int64, entrada string) optim.Estado
	Ruta(fileID int64) string
	Keyframes(fileID int64) ([]float64, error)
	Tocar(fileID int64)
}

// Gestor keeps the HLS playback sessions and cleans up idle ones.
type Gestor struct {
	st            *store.Store
	ej            *ffrun.Ejecutor
	ffmpeg, probe string
	base          string
	op            Opciones
	mu            sync.Mutex
	sesiones      map[string]*Sesion
}

// NuevoGestor creates the gestor; it empties base, because segments are ephemeral.
func NuevoGestor(st *store.Store, ej *ffrun.Ejecutor, ffmpeg, ffprobe, base string, op Opciones) (*Gestor, error) {
	if op.Maximo <= 0 {
		op.Maximo = 2
	}
	if op.Inactividad <= 0 {
		op.Inactividad = 60 * time.Second
	}
	if op.Caducidad <= 0 {
		op.Caducidad = 6 * time.Hour
	}
	if op.Ahora == nil {
		op.Ahora = time.Now
	}
	if err := os.RemoveAll(base); err != nil {
		return nil, fmt.Errorf("session: empty %q: %w", base, err)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, fmt.Errorf("session: create %q: %w", base, err)
	}
	return &Gestor{st: st, ej: ej, ffmpeg: ffmpeg, probe: ffprobe, base: base, op: op, sesiones: map[string]*Sesion{}}, nil
}

// Sesion is an HLS playback: plan, segment starts and lazy corredores.
type Sesion struct {
	g       *Gestor
	id      string
	ruta    string
	plan    playplan.Plan
	total   float64
	vInicio []float64
	aInicio []float64
	vRuta   string // if not empty, the video comes from this artifact (stream 0) rather than the original

	mu         sync.Mutex
	corredores map[string]*Corredor
	inicio     time.Time
	uso        time.Time
	cerrada    bool
}

// Abrir computes the plan for fileID (path already validated). Only the HLS route creates and
// registers a session (without starting ffmpeg); for Directo/Externo it returns an id-less session, only to read the plan.
func (g *Gestor) Abrir(ctx context.Context, fileID int64, ruta string, caps playplan.Caps) (*Sesion, error) {
	f, err := g.st.ObtenerFile(fileID)
	if err != nil {
		return nil, fmt.Errorf("session: read file %d: %w", fileID, err)
	}
	ss, err := g.st.StreamsDeFile(fileID)
	if err != nil {
		return nil, fmt.Errorf("session: read streams: %w", err)
	}
	if len(ss) == 0 {
		return nil, ErrNoPreparado
	}
	s := &Sesion{g: g, ruta: ruta, plan: playplan.Planificar(f.Container, ss, caps), total: f.Duration, corredores: map[string]*Corredor{}}
	var kf []float64
	if q := g.op.Optim; q != nil && s.plan.Via == playplan.Externo && s.plan.Video >= 0 && q.Estado(fileID, ruta).Fase == optim.FaseHecho {
		// The original video is not decoded: the compatible version is used (H.264 8-bit video only).
		kfa, err := q.Keyframes(fileID)
		cod, err2 := g.codecsArtefacto(ctx, q.Ruta(fileID))
		if err == nil && err2 == nil && len(kfa) > 0 {
			ss2 := slices.Clone(ss)
			for i := range ss2 {
				if int(ss2[i].Idx) == s.plan.Video {
					ss2[i].Codec, ss2[i].Profile, ss2[i].Level, ss2[i].BitDepth = "h264", cod.Perfil, cod.Nivel, 8
				}
			}
			// Empty container: never Directo, the original's audio is not in the artifact.
			if p := playplan.Planificar("", ss2, caps); p.Via == playplan.HLS {
				p.Motivo = "compatible version · " + p.Motivo
				s.plan, s.vRuta, kf = p, q.Ruta(fileID), kfa
				q.Tocar(fileID)
			}
		}
	}
	if s.plan.Via != playplan.HLS {
		return s, nil
	}
	if s.total <= 0 {
		return nil, fmt.Errorf("session: file %d has no duration", fileID)
	}
	if kf == nil {
		if kf, err = g.keyframes(ctx, fileID, ruta); err != nil {
			return nil, err
		}
	}
	s.vInicio = keyframes.Segmentar(kf, s.total, 4)
	s.aInicio = hls.IniciosAudio(s.total, 6)
	if len(s.vInicio) == 0 {
		return nil, errors.New("session: the video has no keyframes")
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("session: generate id: %w", err)
	}
	s.id = hex.EncodeToString(b)
	s.inicio = g.op.Ahora()
	s.uso = g.op.Ahora()
	g.mu.Lock()
	for len(g.sesiones) >= g.op.Maximo {
		var viejo *Sesion
		for _, o := range g.sesiones {
			if viejo == nil || o.ultimoUso().Before(viejo.ultimoUso()) {
				viejo = o
			}
		}
		delete(g.sesiones, viejo.id)
		viejo.cerrar()
	}
	g.sesiones[s.id] = s
	g.mu.Unlock()
	return s, nil
}

// codecsArtefacto probes the artifact's video to learn its actual profile and level.
func (g *Gestor) codecsArtefacto(ctx context.Context, ruta string) (probe.Stream, error) {
	mi, err := probe.Ejecutar(ctx, g.probe, ruta)
	if err != nil {
		return probe.Stream{}, fmt.Errorf("session: probe the compatible version: %w", err)
	}
	for _, x := range mi.Streams {
		if x.Tipo == probe.Video && x.Codec == "h264" {
			return x, nil
		}
	}
	return probe.Stream{}, errors.New("session: the compatible version has no H.264 video")
}

// keyframes reads the index from the database, or computes and stores it.
func (g *Gestor) keyframes(ctx context.Context, fileID int64, ruta string) ([]float64, error) {
	if blob, ok, err := g.st.ObtenerKeyframes(fileID); err == nil && ok {
		if kf, err := keyframes.Decodificar(blob); err == nil {
			return kf, nil
		}
	}
	kf, err := keyframes.Indexar(ctx, g.probe, ruta)
	if err != nil {
		return nil, fmt.Errorf("session: index keyframes: %w", err)
	}
	if err := g.st.GuardarKeyframes(fileID, keyframes.Codificar(kf)); err != nil {
		return nil, fmt.Errorf("session: save keyframes: %w", err)
	}
	return kf, nil
}

// Sesion returns the session registered under that id.
func (g *Gestor) Sesion(id string) (*Sesion, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.sesiones[id]
	return s, ok
}

// Limpiar stops the corredores of idle sessions and removes expired ones.
func (g *Gestor) Limpiar() {
	g.mu.Lock()
	defer g.mu.Unlock()
	ahora := g.op.Ahora()
	for id, s := range g.sesiones {
		switch sin := ahora.Sub(s.ultimoUso()); {
		case sin > g.op.Caducidad:
			delete(g.sesiones, id)
			s.cerrar()
		case sin > g.op.Inactividad:
			s.soltar()
		}
	}
	if g.op.TopeCache > 0 {
		if liberado, err := purgar(g.base, g.op.TopeCache, ahora); err != nil {
			slog.Warn("segment cache: purge failed", "error", err)
		} else if liberado > 0 {
			slog.Info("segment cache purged", "liberado_bytes", liberado, "tope_bytes", g.op.TopeCache)
		}
	}
}

// margenPurga is the minimum age of a segment before it can be purged.
const margenPurga = 30 * time.Second

// purgar measures the segments (.mp4/.m4s, except init.mp4) under dir; if they exceed tope it deletes
// the oldest by mtime until below 80 % of tope. It never touches those younger than margenPurga.
func purgar(dir string, tope int64, ahora time.Time) (liberado int64, err error) {
	type seg struct {
		ruta string
		tam  int64
		mod  time.Time
	}
	var segs []seg
	var total int64
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, e error) error {
		if e != nil || d.IsDir() {
			return nil // a directory that disappears (closed session) is not a failure
		}
		ext := filepath.Ext(p)
		if d.Name() == "init.mp4" || (ext != ".mp4" && ext != ".m4s") {
			return nil
		}
		if info, e := d.Info(); e == nil {
			segs = append(segs, seg{p, info.Size(), info.ModTime()})
			total += info.Size()
		}
		return nil
	})
	if err != nil || total <= tope {
		return 0, err
	}
	objetivo := tope / 10 * 8
	sort.Slice(segs, func(i, j int) bool { return segs[i].mod.Before(segs[j].mod) })
	for _, s := range segs {
		if total <= objetivo || ahora.Sub(s.mod) < margenPurga {
			break // the rest are even more recent
		}
		if os.Remove(s.ruta) == nil {
			total -= s.tam
			liberado += s.tam
		}
	}
	return liberado, nil
}

// Cerrar closes all sessions (orderly shutdown).
func (g *Gestor) Cerrar() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, s := range g.sesiones {
		delete(g.sesiones, id)
		s.cerrar()
	}
}

// ID returns the session id ("" if the route is not HLS).
func (s *Sesion) ID() string { return s.id }

// Plan returns the playback plan.
func (s *Sesion) Plan() playplan.Plan { return s.plan }

// Duracion returns the total duration in seconds.
func (s *Sesion) Duracion() float64 { return s.total }

// Master returns the master playlist with audio track a (position in the plan; <0 = the default).
func (s *Sesion) Master(a int) string { s.tocar(); return hls.Master(s.plan, 0, a) }

// Playlist returns the playlist of a rendition ("v", "a0", "a1"...).
func (s *Sesion) Playlist(rend string) (string, error) {
	ini, _, _, err := s.rendition(rend)
	if err != nil {
		return "", err
	}
	s.tocar()
	return hls.Media(ini, s.total, rend), nil
}

// Init returns the init.mp4 of the rendition.
func (s *Sesion) Init(ctx context.Context, rend string) ([]byte, error) {
	c, err := s.corredor(rend)
	if err != nil {
		return nil, err
	}
	return c.Init(ctx)
}

// Segmento returns segment n of the rendition (ErrFueraDeRango if it does not exist).
func (s *Sesion) Segmento(ctx context.Context, rend string, n int) ([]byte, error) {
	c, err := s.corredor(rend)
	if err != nil {
		return nil, err
	}
	return c.Segmento(ctx, n)
}

// rendition resolves the name into starts, stream index and action.
func (s *Sesion) rendition(rend string) (ini []float64, stream int, acc playplan.Accion, err error) {
	if rend == "v" {
		if s.vRuta != "" {
			return s.vInicio, 0, "", nil
		}
		return s.vInicio, s.plan.Video, "", nil
	}
	if i, e := strconv.Atoi(strings.TrimPrefix(rend, "a")); e == nil && rend == "a"+strconv.Itoa(i) &&
		i >= 0 && i < len(s.plan.Audios) {
		return s.aInicio, s.plan.Audios[i].Idx, s.plan.Audios[i].Accion, nil
	}
	return nil, 0, "", fmt.Errorf("%w: %q", ErrRendition, rend)
}

// corredor returns the rendition's corredor (creating it if needed) and marks use.
func (s *Sesion) corredor(rend string) (*Corredor, error) {
	ini, stream, acc, err := s.rendition(rend)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cerrada {
		return nil, errors.New("session closed")
	}
	s.uso = s.g.op.Ahora()
	if c, ok := s.corredores[rend]; ok {
		return c, nil
	}
	tipo := Audio
	if rend == "v" {
		tipo = Video
	}
	entrada := s.ruta
	if rend == "v" && s.vRuta != "" {
		entrada = s.vRuta
	}
	c, err := Nuevo(Config{Ejecutor: s.g.ej, FFmpeg: s.g.ffmpeg, Entrada: entrada, Stream: stream, Tipo: tipo,
		Accion: acc, Inicios: ini, Total: s.total, Dir: filepath.Join(s.g.base, s.id, rend)})
	if err != nil {
		return nil, err
	}
	s.corredores[rend] = c
	return c, nil
}

func (s *Sesion) tocar() {
	s.mu.Lock()
	s.uso = s.g.op.Ahora()
	s.mu.Unlock()
}

func (s *Sesion) ultimoUso() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.uso
}

// soltar closes the corredores (kills ffmpeg and deletes segments) while keeping the session.
func (s *Sesion) soltar() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for r, c := range s.corredores {
		_ = c.Cerrar()
		delete(s.corredores, r)
	}
	_ = os.RemoveAll(filepath.Join(s.g.base, s.id))
}

func (s *Sesion) cerrar() {
	s.soltar()
	s.mu.Lock()
	s.cerrada = true
	s.mu.Unlock()
}

// Activas returns how many playback sessions are open.
func (g *Gestor) Activas() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.sesiones)
}

// Resumen describes an open session for the admin panel.
// Via is "remux", "audio" (transcoded audio present) or "version" (video from the compatible version).
type Resumen struct {
	ID, Archivo, Via string
	Desde            time.Time
}

// Resumenes lists the open HLS sessions, oldest first. Direct playback
// by Range (/file) does not go through the gestor, so it does not appear here.
func (g *Gestor) Resumenes() []Resumen {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]Resumen, 0, len(g.sesiones))
	for _, s := range g.sesiones {
		via := "remux"
		if s.vRuta != "" {
			via = "version"
		} else {
			for _, a := range s.plan.Audios {
				if a.Accion != playplan.Copiar {
					via = "audio"
				}
			}
		}
		out = append(out, Resumen{ID: s.id, Archivo: filepath.Base(s.ruta), Via: via, Desde: s.inicio})
	}
	slices.SortFunc(out, func(a, b Resumen) int { return a.Desde.Compare(b.Desde) })
	return out
}
