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

// ErrRendition se devuelve cuando la sesión no tiene la rendition pedida.
var ErrRendition = errors.New("rendition inexistente")

// ErrNoPreparado indica que el archivo aún no tiene streams (no se ha preparado).
var ErrNoPreparado = errors.New("archivo no preparado")

// Opciones ajusta el Gestor; los valores a cero toman el valor por defecto.
type Opciones struct {
	Maximo      int              // sesiones HLS simultáneas (2)
	Inactividad time.Duration    // sin uso: se paran los corredores (60 s)
	Caducidad   time.Duration    // sin uso: se elimina la sesión (6 h)
	Ahora       func() time.Time // reloj (time.Now)
	TopeCache   int64            // bytes máximos de segmentos en disco; 0 = sin purga
	Optim       ColaOptim        // versiones compatibles de vídeo (nil = no se usan)
}

// ColaOptim es lo que el gestor necesita de la cola de optimización (la implementa *optim.Cola).
type ColaOptim interface {
	Estado(fileID int64, entrada string) optim.Estado
	Ruta(fileID int64) string
	Keyframes(fileID int64) ([]float64, error)
	Tocar(fileID int64)
}

// Gestor mantiene las sesiones de reproducción HLS y limpia las inactivas.
type Gestor struct {
	st            *store.Store
	ej            *ffrun.Ejecutor
	ffmpeg, probe string
	base          string
	op            Opciones
	mu            sync.Mutex
	sesiones      map[string]*Sesion
}

// NuevoGestor crea el gestor; vacía base, porque los segmentos son efímeros.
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
		return nil, fmt.Errorf("sesión: vaciar %q: %w", base, err)
	}
	if err := os.MkdirAll(base, 0o755); err != nil {
		return nil, fmt.Errorf("sesión: crear %q: %w", base, err)
	}
	return &Gestor{st: st, ej: ej, ffmpeg: ffmpeg, probe: ffprobe, base: base, op: op, sesiones: map[string]*Sesion{}}, nil
}

// Sesion es una reproducción HLS: plan, inicios de segmentos y corredores perezosos.
type Sesion struct {
	g       *Gestor
	id      string
	ruta    string
	plan    playplan.Plan
	total   float64
	vInicio []float64
	aInicio []float64
	vRuta   string // si no está vacío, el vídeo sale de este artefacto (stream 0) y no del original

	mu         sync.Mutex
	corredores map[string]*Corredor
	inicio     time.Time
	uso        time.Time
	cerrada    bool
}

// Abrir calcula el plan de fileID (ruta ya validada). Solo la vía HLS crea y registra una sesión
// (sin lanzar ffmpeg); en Directo/Externo devuelve una sesión sin id, solo para leer el plan.
func (g *Gestor) Abrir(ctx context.Context, fileID int64, ruta string, caps playplan.Caps) (*Sesion, error) {
	f, err := g.st.ObtenerFile(fileID)
	if err != nil {
		return nil, fmt.Errorf("sesión: leer file %d: %w", fileID, err)
	}
	ss, err := g.st.StreamsDeFile(fileID)
	if err != nil {
		return nil, fmt.Errorf("sesión: leer streams: %w", err)
	}
	if len(ss) == 0 {
		return nil, ErrNoPreparado
	}
	s := &Sesion{g: g, ruta: ruta, plan: playplan.Planificar(f.Container, ss, caps), total: f.Duration, corredores: map[string]*Corredor{}}
	var kf []float64
	if q := g.op.Optim; q != nil && s.plan.Via == playplan.Externo && s.plan.Video >= 0 && q.Estado(fileID, ruta).Fase == optim.FaseHecho {
		// El vídeo original no se decodifica: se usa la versión compatible (solo vídeo H.264 8 bits).
		kfa, err := q.Keyframes(fileID)
		cod, err2 := g.codecsArtefacto(ctx, q.Ruta(fileID))
		if err == nil && err2 == nil && len(kfa) > 0 {
			ss2 := slices.Clone(ss)
			for i := range ss2 {
				if int(ss2[i].Idx) == s.plan.Video {
					ss2[i].Codec, ss2[i].Profile, ss2[i].Level, ss2[i].BitDepth = "h264", cod.Perfil, cod.Nivel, 8
				}
			}
			// Contenedor vacío: nunca Directo, el audio del original no está en el artefacto.
			if p := playplan.Planificar("", ss2, caps); p.Via == playplan.HLS {
				p.Motivo = "versión compatible · " + p.Motivo
				s.plan, s.vRuta, kf = p, q.Ruta(fileID), kfa
				q.Tocar(fileID)
			}
		}
	}
	if s.plan.Via != playplan.HLS {
		return s, nil
	}
	if s.total <= 0 {
		return nil, fmt.Errorf("sesión: el file %d no tiene duración", fileID)
	}
	if kf == nil {
		if kf, err = g.keyframes(ctx, fileID, ruta); err != nil {
			return nil, err
		}
	}
	s.vInicio = keyframes.Segmentar(kf, s.total, 4)
	s.aInicio = hls.IniciosAudio(s.total, 6)
	if len(s.vInicio) == 0 {
		return nil, errors.New("sesión: el vídeo no tiene keyframes")
	}
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("sesión: generar id: %w", err)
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

// codecsArtefacto sondea el vídeo del artefacto para conocer su perfil y nivel reales.
func (g *Gestor) codecsArtefacto(ctx context.Context, ruta string) (probe.Stream, error) {
	mi, err := probe.Ejecutar(ctx, g.probe, ruta)
	if err != nil {
		return probe.Stream{}, fmt.Errorf("sesión: sondear la versión compatible: %w", err)
	}
	for _, x := range mi.Streams {
		if x.Tipo == probe.Video && x.Codec == "h264" {
			return x, nil
		}
	}
	return probe.Stream{}, errors.New("sesión: la versión compatible no tiene vídeo H.264")
}

// keyframes lee el índice de la base o lo calcula y lo guarda.
func (g *Gestor) keyframes(ctx context.Context, fileID int64, ruta string) ([]float64, error) {
	if blob, ok, err := g.st.ObtenerKeyframes(fileID); err == nil && ok {
		if kf, err := keyframes.Decodificar(blob); err == nil {
			return kf, nil
		}
	}
	kf, err := keyframes.Indexar(ctx, g.probe, ruta)
	if err != nil {
		return nil, fmt.Errorf("sesión: indexar keyframes: %w", err)
	}
	if err := g.st.GuardarKeyframes(fileID, keyframes.Codificar(kf)); err != nil {
		return nil, fmt.Errorf("sesión: guardar keyframes: %w", err)
	}
	return kf, nil
}

// Sesion devuelve la sesión registrada con ese id.
func (g *Gestor) Sesion(id string) (*Sesion, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	s, ok := g.sesiones[id]
	return s, ok
}

// Limpiar para los corredores de las sesiones inactivas y elimina las caducadas.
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
			slog.Warn("caché de segmentos: error al purgar", "error", err)
		} else if liberado > 0 {
			slog.Info("caché de segmentos purgada", "liberado_bytes", liberado, "tope_bytes", g.op.TopeCache)
		}
	}
}

// margenPurga es la antigüedad mínima de un segmento para poder purgarlo.
const margenPurga = 30 * time.Second

// purgar mide los segmentos (.mp4/.m4s, salvo init.mp4) bajo dir; si superan tope borra los más
// antiguos por mtime hasta quedar bajo el 80 % del tope. Nunca toca los de menos de margenPurga.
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
			return nil // un directorio que desaparece (sesión cerrada) no es un fallo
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
			break // el resto es aún más reciente
		}
		if os.Remove(s.ruta) == nil {
			total -= s.tam
			liberado += s.tam
		}
	}
	return liberado, nil
}

// Cerrar cierra todas las sesiones (apagado ordenado).
func (g *Gestor) Cerrar() {
	g.mu.Lock()
	defer g.mu.Unlock()
	for id, s := range g.sesiones {
		delete(g.sesiones, id)
		s.cerrar()
	}
}

// ID devuelve el id de la sesión ("" si la vía no es HLS).
func (s *Sesion) ID() string { return s.id }

// Plan devuelve el plan de reproducción.
func (s *Sesion) Plan() playplan.Plan { return s.plan }

// Duracion devuelve la duración total en segundos.
func (s *Sesion) Duracion() float64 { return s.total }

// Master devuelve la playlist maestra.
// Master devuelve el master con la pista de audio a (posición en el plan; <0 = la default).
func (s *Sesion) Master(a int) string { s.tocar(); return hls.Master(s.plan, 0, a) }

// Playlist devuelve la playlist de una rendition ("v", "a0", "a1"...).
func (s *Sesion) Playlist(rend string) (string, error) {
	ini, _, _, err := s.rendition(rend)
	if err != nil {
		return "", err
	}
	s.tocar()
	return hls.Media(ini, s.total, rend), nil
}

// Init devuelve el init.mp4 de la rendition.
func (s *Sesion) Init(ctx context.Context, rend string) ([]byte, error) {
	c, err := s.corredor(rend)
	if err != nil {
		return nil, err
	}
	return c.Init(ctx)
}

// Segmento devuelve el segmento n de la rendition (ErrFueraDeRango si no existe).
func (s *Sesion) Segmento(ctx context.Context, rend string, n int) ([]byte, error) {
	c, err := s.corredor(rend)
	if err != nil {
		return nil, err
	}
	return c.Segmento(ctx, n)
}

// rendition resuelve el nombre en inicios, índice de stream y acción.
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

// corredor devuelve (creándolo si hace falta) el corredor de la rendition y marca el uso.
func (s *Sesion) corredor(rend string) (*Corredor, error) {
	ini, stream, acc, err := s.rendition(rend)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cerrada {
		return nil, errors.New("sesión cerrada")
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

// soltar cierra los corredores (mata ffmpeg y borra segmentos) conservando la sesión.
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

// Activas devuelve cuántas sesiones de reproducción hay abiertas.
func (g *Gestor) Activas() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return len(g.sesiones)
}

// Resumen describe una sesión abierta para el panel de administración.
// Vía es "remux", "audio" (hay audio transcodificado) o "version" (vídeo de la versión compatible).
type Resumen struct {
	ID, Archivo, Via string
	Desde            time.Time
}

// Resumenes lista las sesiones HLS abiertas, la más antigua primero. La reproducción directa
// por Range (/file) no pasa por el gestor, así que no aparece aquí.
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
