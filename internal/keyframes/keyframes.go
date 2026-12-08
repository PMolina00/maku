// Package keyframes indexa los keyframes de vídeo de un archivo y calcula los segmentos HLS.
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

// Indexar devuelve, ordenados y sin duplicados, los pts (s) de los keyframes del primer vídeo.
// Lee la salida de ffprobe en streaming: un largometraje tiene cientos de miles de paquetes.
func Indexar(ctx context.Context, ffprobe, archivo string) ([]float64, error) {
	cmd := exec.CommandContext(ctx, ffprobe, "-v", "error", "-select_streams", "v:0",
		"-show_entries", "packet=pts_time,flags", "-of", "csv=p=0", archivo)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("indexar %s: %w", archivo, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("indexar %s: %w", archivo, err)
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
		cmd.Process.Kill() // desbloquea a ffprobe si seguía escribiendo
	}
	if err := cmd.Wait(); errLec == nil && err != nil {
		errLec = fmt.Errorf("ffprobe: %w", err)
	}
	if errLec != nil {
		return nil, fmt.Errorf("indexar %s: %w", archivo, errLec)
	}
	if len(kf) == 0 {
		return nil, fmt.Errorf("indexar %s: sin keyframes", archivo)
	}
	slices.Sort(kf)
	return slices.Compact(kf), nil
}

// ErrIndiceRapido indica que el índice por saltos no es fiable y hay que usar Indexar (lectura completa).
var ErrIndiceRapido = errors.New("índice rápido de keyframes no válido")

const (
	pasoRapido      = 4.0  // s entre saltos: los segmentos HLS duran >= 4 s, no hacen falta todos los keyframes
	maxIntervalos   = 1500 // intervalos por invocación de ffprobe, para no exceder el límite de argumentos
	primerKFMaximo  = 1.5  // s: el primer keyframe debe estar cerca del inicio
	huecoMaximoRapi = 30.0 // s: cobertura mínima exigida al final o media de un keyframe cada tanto
)

// tandas reparte los instantes 0, paso, 2·paso... (< duracion) en grupos de como mucho max.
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

// validarRapido comprueba que el índice por saltos parece completo; si no, devuelve ErrIndiceRapido.
func validarRapido(kf []float64, duracion float64) error {
	if len(kf) == 0 {
		return fmt.Errorf("%w: sin keyframes", ErrIndiceRapido)
	}
	if kf[0] > primerKFMaximo {
		return fmt.Errorf("%w: el primero está en %.1f s", ErrIndiceRapido, kf[0])
	}
	for i := 1; i < len(kf); i++ {
		if kf[i] <= kf[i-1] {
			return fmt.Errorf("%w: no es estrictamente creciente", ErrIndiceRapido)
		}
	}
	if kf[len(kf)-1] < duracion-huecoMaximoRapi && float64(len(kf)) < duracion/huecoMaximoRapi {
		return fmt.Errorf("%w: no cubre la duración (%d keyframes en %.0f s)", ErrIndiceRapido, len(kf), duracion)
	}
	return nil
}

// IndexarRapido devuelve keyframes reales del primer vídeo saltando cada 4 s con -read_intervals
// ("T%+#1" busca T y lee un paquete: el demuxer aterriza en el keyframe anterior o igual, el mismo
// índice que usa ffmpeg -ss). No lista todos los keyframes, pero sí los suficientes para segmentar.
// Si el resultado no es fiable devuelve un error que cumple errors.Is(err, ErrIndiceRapido).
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
			return nil, fmt.Errorf("indexar rápido %s: %w", ruta, err)
		}
		for _, l := range strings.Split(string(out), "\n") {
			pts, flags, _ := strings.Cut(strings.TrimSpace(l), ",")
			if pts == "" || pts == "N/A" || !strings.Contains(flags, "K") {
				continue
			}
			t, err := strconv.ParseFloat(pts, 64)
			if err != nil {
				return nil, fmt.Errorf("indexar rápido %s: pts_time %q: %w", ruta, pts, err)
			}
			kf = append(kf, t)
		}
	}
	slices.Sort(kf)
	kf = slices.Compact(kf)
	if err := validarRapido(kf, duracion); err != nil {
		return nil, fmt.Errorf("indexar rápido %s: %w", ruta, err)
	}
	return kf, nil
}

// Segmentar devuelve los inicios de los segmentos. Regla (la de SP-3): se acumulan GOPs desde el
// último corte y se cierra el segmento cuando dura >= umbral; el primer inicio es kf[0]. El último
// GOP siempre cierra segmento, así que el segmento final puede durar menos que el umbral (no se
// fusiona con el anterior). La duración de cada segmento es inicio siguiente - inicio, y total - inicio el último (total no se usa aquí).
func Segmentar(kf []float64, total, umbral float64) []float64 {
	var inicios []float64
	for _, k := range kf {
		if len(inicios) == 0 || k-inicios[len(inicios)-1] >= umbral {
			inicios = append(inicios, k)
		}
	}
	return inicios
}

// Codificar serializa los keyframes como float64 little-endian consecutivos.
func Codificar(kf []float64) []byte {
	b := make([]byte, 0, 8*len(kf))
	for _, k := range kf {
		b = binary.LittleEndian.AppendUint64(b, math.Float64bits(k))
	}
	return b
}

// Decodificar invierte Codificar; falla si la longitud no es múltiplo de 8.
func Decodificar(b []byte) ([]float64, error) {
	if len(b)%8 != 0 {
		return nil, fmt.Errorf("blob de keyframes con longitud inválida (%d bytes)", len(b))
	}
	kf := make([]float64, 0, len(b)/8)
	for ; len(b) > 0; b = b[8:] {
		kf = append(kf, math.Float64frombits(binary.LittleEndian.Uint64(b)))
	}
	return kf, nil
}
