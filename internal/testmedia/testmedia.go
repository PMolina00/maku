// Package testmedia genera con ffmpeg muestras de vídeo pequeñas para los tests.
// Todos los helpers saltan el test si no hay ffmpeg/ffprobe en el PATH.
package testmedia

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Herramientas devuelve las rutas de ffmpeg y ffprobe, o salta el test si faltan.
// En snap, ffprobe se instala como "ffmpeg.ffprobe": se prueba también ese nombre.
func Herramientas(tb testing.TB) (ffmpeg, ffprobe string) {
	tb.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		tb.Skip("ffmpeg no está en el PATH")
	}
	for _, n := range []string{"ffprobe", "ffmpeg.ffprobe"} {
		if ffprobe, err = exec.LookPath(n); err == nil {
			return ffmpeg, ffprobe
		}
	}
	tb.Skip("ffprobe no está en el PATH")
	return "", ""
}

// ejecutar lanza ffmpeg con los argumentos y falla el test si ffmpeg falla.
func ejecutar(tb testing.TB, args ...string) {
	tb.Helper()
	ffmpeg, _ := Herramientas(tb)
	args = append([]string{"-v", "error", "-y"}, args...)
	if salida, err := exec.Command(ffmpeg, args...).CombinedOutput(); err != nil {
		tb.Fatalf("testmedia: ffmpeg %s: %v\n%s", strings.Join(args, " "), err, salida)
	}
}

func video(dur int) []string {
	return []string{"-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=" + strconv.Itoa(dur)}
}

func audio(dur, hz int) []string {
	return []string{"-f", "lavfi", "-i", "sine=frequency=" + strconv.Itoa(hz) + ":sample_rate=48000:duration=" + strconv.Itoa(dur)}
}

func escribir(tb testing.TB, dir, nombre, contenido string) string {
	tb.Helper()
	ruta := filepath.Join(dir, nombre)
	if err := os.WriteFile(ruta, []byte(contenido), 0o644); err != nil {
		tb.Fatal(err)
	}
	return ruta
}

const ass = `[Script Info]
ScriptType: v4.00+
PlayResX: 320
PlayResY: 180

[V4+ Styles]
Format: Name, Fontname, Fontsize, PrimaryColour, OutlineColour, BackColour, Bold, Italic, Alignment, MarginL, MarginR, MarginV
Style: Default,DejaVu Sans Mono,20,&H00FFFFFF,&H00000000,&H00000000,0,0,2,10,10,10

[Events]
Format: Layer, Start, End, Style, Name, MarginL, MarginR, MarginV, Effect, Text
Dialogue: 0,0:00:00.50,0:00:02.00,Default,,0,0,0,,Hola maku
`

const srt = "1\n00:00:00,500 --> 00:00:02,000\nHola maku\n"

// MKV genera un MKV de 4 s: H.264, audio AAC estéreo (jpn) y AC3 5.1 (eng),
// subtítulos ASS (spa) y SRT (eng) y una fuente TTF adjunta.
func MKV(tb testing.TB) string {
	tb.Helper()
	dir := DirTemp(tb)
	fuente := filepath.Join(dirPaquete(), "testdata", "DejaVuSansMono-Oblique.ttf")
	salida := filepath.Join(dir, "muestra.mkv")
	args := append(video(4), audio(4, 440)...)
	args = append(args, audio(4, 880)...)
	args = append(args, "-i", escribir(tb, dir, "s.ass", ass), "-i", escribir(tb, dir, "s.srt", srt),
		"-attach", fuente, "-metadata:s:t:0", "mimetype=font/ttf",
		"-map", "0:v", "-map", "1:a", "-map", "2:a", "-map", "3:s", "-map", "4:s",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a:0", "aac", "-ac:a:0", "2",
		"-c:a:1", "ac3", "-ac:a:1", "6", "-c:s:0", "ass", "-c:s:1", "srt",
		"-metadata:s:a:0", "language=jpn", "-metadata:s:a:1", "language=eng",
		"-metadata:s:s:0", "language=spa", "-metadata:s:s:1", "language=eng", salida)
	ejecutar(tb, args...)
	return salida
}

// MP4 genera un MP4 de 3 s con H.264 y AAC.
func MP4(tb testing.TB) string {
	tb.Helper()
	salida := filepath.Join(DirTemp(tb), "muestra.mp4")
	ejecutar(tb, append(append(video(3), audio(3, 440)...),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", salida)...)
	return salida
}

// AVI genera un AVI de 3 s con MPEG-4 Part 2 y MP3.
func AVI(tb testing.TB) string {
	tb.Helper()
	salida := filepath.Join(DirTemp(tb), "muestra.avi")
	ejecutar(tb, append(append(video(3), audio(3, 440)...),
		"-c:v", "mpeg4", "-c:a", "libmp3lame", salida)...)
	return salida
}

// TiemposGOP son los instantes (s) de los keyframes forzados de MKVGOP: GOP irregulares
// (2,4 / 1,2 / 3,6 / 1,8 / 2,0 s). Son múltiplos de 1/25 s para caer justo en un fotograma.
var TiemposGOP = []float64{0, 2.4, 3.6, 7.2, 9.0}

// MKVGOP genera un MKV de 11 s (H.264 y AAC) cuyos únicos keyframes están en TiemposGOP.
func MKVGOP(tb testing.TB) string {
	tb.Helper()
	salida := filepath.Join(DirTemp(tb), "gop.mkv")
	var ts []string
	for _, t := range TiemposGOP {
		ts = append(ts, strconv.FormatFloat(t, 'f', -1, 64))
	}
	ejecutar(tb, append(append(video(11), audio(11, 440)...),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-sc_threshold", "0", "-g", "1000",
		"-force_key_frames", strings.Join(ts, ","), "-c:a", "aac", salida)...)
	return salida
}

// MKVAudio genera un MKV de 4 s con vídeo H.264 y una pista de audio (stream 1) codificada con
// codec y los argumentos extra (p. ej. "-strict", "-2"). Salta el test si el ffmpeg no sabe
// codificar ese códec.
func MKVAudio(tb testing.TB, codec string, args ...string) string {
	tb.Helper()
	ffmpeg, _ := Herramientas(tb)
	if salida, _ := exec.Command(ffmpeg, "-hide_banner", "-encoders").CombinedOutput(); !strings.Contains(string(salida), " "+codec+" ") {
		tb.Skipf("este ffmpeg no incluye el codificador %s", codec)
	}
	salida := filepath.Join(DirTemp(tb), "audio-"+codec+".mkv")
	a := append(append(video(4), audio(4, 440)...), "-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", codec)
	ejecutar(tb, append(append(a, args...), salida)...)
	return salida
}

// dirPaquete devuelve el directorio de este paquete (para localizar testdata).
func dirPaquete() string {
	_, f, _, _ := runtime.Caller(0)
	return filepath.Dir(f)
}

// DirTemp devuelve un directorio temporal del test donde ffmpeg puede leer y escribir.
// El ffmpeg de snap está confinado y no ve /tmp: en ese caso se crea bajo el home.
func DirTemp(tb testing.TB) string {
	tb.Helper()
	ffmpeg, _ := Herramientas(tb)
	if !strings.HasPrefix(ffmpeg, "/snap/") {
		return tb.TempDir()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		tb.Fatalf("testmedia: directorio home: %v", err)
	}
	dir, err := os.MkdirTemp(home, "maku-test-*")
	if err != nil {
		tb.Fatalf("testmedia: crear directorio temporal: %v", err)
	}
	tb.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
