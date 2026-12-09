// Package keyframes indexes the video keyframes of a file and computes the HLS segments.
package keyframes

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"slices"
	"strconv"
	"strings"
)

// Indexar returns the pts (s) of the first video's keyframes, sorted and without duplicates.
// It reads the ffprobe output as a stream: a feature film has hundreds of thousands of packets.
func Indexar(ctx context.Context, ffprobe, archivo string) ([]float64, error) {
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", archivo)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("index %s: %w", archivo, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("index %s: %w", archivo, err)
	}
	var kf []float64
	var errLec error
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		pts, flags, _ := strings.Cut(strings.TrimSpace(sc.Text()), ",") // pts_time,flags
		if pts == "N/A" || !strings.Contains(flags, "K") {
			continue
		}
		t, err := strconv.ParseFloat(pts, 64)
		if err != nil {
			errLec = fmt.Errorf("pts_time %q: %w", pts, err)
			break
		}
		kf = append(kf, t)
	}
	if errLec == nil {
		errLec = sc.Err()
	}
	if errLec != nil {
		cmd.Process.Kill() // unblocks ffprobe if it was still writing
	}
	if err := cmd.Wait(); errLec == nil && err != nil {
		errLec = fmt.Errorf("ffprobe: %w", err)
	}
	if errLec != nil {
		return nil, fmt.Errorf("index %s: %w", archivo, errLec)
	}
	if len(kf) == 0 {
		return nil, fmt.Errorf("index %s: no keyframes", archivo)
	}
	slices.Sort(kf)
	return slices.Compact(kf), nil
}

// ErrIndiceRapido indicates that the jump-based index is not reliable and Indexar (full read) must be used.
var ErrIndiceRapido = errors.New("invalid fast keyframe index")

const (
	pasoRapido      = 4.0  // s between jumps: HLS segments last >= 4 s, so not every keyframe is needed
	maxIntervalos   = 1500 // intervals per ffprobe invocation, to stay within the argument limit
	primerKFMaximo  = 1.5  // s: the first keyframe must be near the start
	huecoMaximoRapi = 30.0 // s: minimum coverage required at the end, or on average one keyframe per this interval
)

// tandas splits the instants 0, paso, 2·paso... (< duracion) into groups of at most max.
func tandas(duracion, paso float64, max int) [][]float64 {
	var out [][]float64
	var cur []float64
	for i := 0; float64(i)*paso < duracion || i == 0; i++ {
		if len(cur) == max {
			out, cur = append(out, cur), nil
		}
		cur = append(cur, float64(i)*paso)
	}
	return append(out, cur)
}

// validarRapido checks that the jump-based index looks complete; otherwise it returns ErrIndiceRapido.
func validarRapido(kf []float64, duracion float64) error {
	if len(kf) == 0 {
		return fmt.Errorf("%w: no keyframes", ErrIndiceRapido)
	}
	if kf[0] > primerKFMaximo {
		return fmt.Errorf("%w: the first is at %.1f s", ErrIndiceRapido, kf[0])
	}
	for i := 1; i < len(kf); i++ {
		if kf[i] <= kf[i-1] {
			return fmt.Errorf("%w: not strictly increasing", ErrIndiceRapido)
		}
	}
	if kf[len(kf)-1] < duracion-huecoMaximoRapi && float64(len(kf)) < duracion/huecoMaximoRapi {
		return fmt.Errorf("%w: does not cover the duration (%d keyframes in %.0f s)", ErrIndiceRapido, len(kf), duracion)
	}
	return nil
}

// IndexarRapido returns real keyframes of the first video, jumping every 4 s with -read_intervals
// ("T%+#1" seeks to T and reads one packet: the demuxer lands on the previous-or-equal keyframe, the same
// index ffmpeg -ss uses). It does not list every keyframe, but enough to segment.
// If the result is not reliable it returns an error satisfying errors.Is(err, ErrIndiceRapido).
func IndexarRapido(ctx context.Context, ffprobe, ruta string, duracion float64) ([]float64, error) {
	var kf []float64
	for _, tanda := range tandas(duracion, pasoRapido, maxIntervalos) {
		partes := make([]string, len(tanda))
		for i, t := range tanda {
			partes[i] = strconv.FormatFloat(t, 'f', 3, 64) + "%+#1"
		}
		out, err := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
			"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0",
			"-read_intervals", strings.Join(partes, ","), ruta).Output()
		if err != nil {
			return nil, fmt.Errorf("fast index %s: %w", ruta, err)
		}
		for _, l := range strings.Split(string(out), "\n") {
			pts, flags, _ := strings.Cut(strings.TrimSpace(l), ",")
			if pts == "" || pts == "N/A" || !strings.Contains(flags, "K") {
				continue
			}
			t, err := strconv.ParseFloat(pts, 64)
			if err != nil {
				return nil, fmt.Errorf("fast index %s: pts_time %q: %w", ruta, pts, err)
			}
			kf = append(kf, t)
		}
	}
	slices.Sort(kf)
	kf = slices.Compact(kf)
	if err := validarRapido(kf, duracion); err != nil {
		return nil, fmt.Errorf("fast index %s: %w", ruta, err)
	}
	return kf, nil
}

// Segmentar returns the segment starts. Rule: GOPs are accumulated since the last cut and the
// segment is closed once it lasts >= umbral; the first start is kf[0]. The last GOP always closes
// a segment, so the final segment may last less than the threshold (it is not merged with the
// previous one). Each segment's duration is next start - start, and total - start for the last one (total is not used here).
func Segmentar(kf []float64, total, umbral float64) []float64 {
	var inicios []float64
	for _, k := range kf {
		if len(inicios) == 0 || k-inicios[len(inicios)-1] >= umbral {
			inicios = append(inicios, k)
		}
	}
	return inicios
}

// Codificar serializes the keyframes as consecutive little-endian float64 values.
func Codificar(kf []float64) []byte {
	b := make([]byte, 0, 8*len(kf))
	for _, k := range kf {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(k))
	}
	return b
}

// Decodificar reverses Codificar; it fails if the length is not a multiple of 8.
func Decodificar(b []byte) ([]float64, error) {
	if len(b)%8 != 0 {
		return nil, fmt.Errorf("keyframes blob with invalid length (%d bytes)", len(b))
	}
	kf := make([]float64, 0, len(b)/8)
	for ; len(b) > 0; b = b[8:] {
		kf = append(kf, math.Float64frombits(binary.LittleEndian.Uint64(b)))
	}
	return kf, nil
}
