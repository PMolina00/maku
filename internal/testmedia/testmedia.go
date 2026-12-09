// Package testmedia generates small video samples with ffmpeg for tests.
// All helpers skip the test if ffmpeg/ffprobe are not in the PATH.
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

// Herramientas returns the paths of ffmpeg and ffprobe, or skips the test if missing.
// On snap, ffprobe is installed as "ffmpeg.ffprobe": that name is tried too.
func Herramientas(tb testing.TB) (ffmpeg, ffprobe string) {
	tb.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		tb.Skip("ffmpeg is not in the PATH")
	}
	for _, n := range []string{"ffprobe", "ffmpeg.ffprobe"} {
		if ffprobe, err = exec.LookPath(n); err == nil {
			return ffmpeg, ffprobe
		}
	}
	tb.Skip("ffprobe is not in the PATH")
	return "", ""
}

// ejecutar runs ffmpeg with the arguments and fails the test if ffmpeg fails.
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

// MKV generates a 4 s MKV: H.264, stereo AAC audio (jpn) and AC3 5.1 (eng),
// ASS (spa) and SRT (eng) subtitles and an attached TTF font.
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

// MP4 generates a 3 s MP4 with H.264 and AAC.
func MP4(tb testing.TB) string {
	tb.Helper()
	salida := filepath.Join(DirTemp(tb), "muestra.mp4")
	ejecutar(tb, append(append(video(3), audio(3, 440)...),
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", salida)...)
	return salida
}

// AVI generates a 3 s AVI with MPEG-4 Part 2 and MP3.
func AVI(tb testing.TB) string {
	tb.Helper()
	salida := filepath.Join(DirTemp(tb), "muestra.avi")
	ejecutar(tb, append(append(video(3), audio(3, 440)...),
		"-c:v", "mpeg4", "-c:a", "libmp3lame", salida)...)
	return salida
}

// TiemposGOP are the times (s) of the forced keyframes of MKVGOP: irregular GOPs
// (2.4 / 1.2 / 3.6 / 1.8 / 2.0 s). They are multiples of 1/25 s so they land exactly on a frame.
var TiemposGOP = []float64{0, 2.4, 3.6, 7.2, 9.0}

// MKVGOP generates an 11 s MKV (H.264 and AAC) whose only keyframes are at TiemposGOP.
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

// MKVAudio generates a 4 s MKV with H.264 video and one audio track (stream 1) encoded with
// codec and the extra arguments (e.g. "-strict", "-2"). It skips the test if ffmpeg cannot
// encode that codec.
func MKVAudio(tb testing.TB, codec string, args ...string) string {
	tb.Helper()
	ffmpeg, _ := Herramientas(tb)
	if salida, _ := exec.Command(ffmpeg, "-hide_banner", "-encoders").CombinedOutput(); !strings.Contains(string(salida), " "+codec+" ") {
		tb.Skipf("this ffmpeg does not include the %s encoder", codec)
	}
	salida := filepath.Join(DirTemp(tb), "audio-"+codec+".mkv")
	a := append(append(video(4), audio(4, 440)...), "-map", "0:v", "-map", "1:a",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", codec)
	ejecutar(tb, append(append(a, args...), salida)...)
	return salida
}

// dirPaquete returns this package's directory (to locate testdata).
func dirPaquete() string {
	_, f, _, _ := runtime.Caller(0)
	return filepath.Dir(f)
}

// DirTemp returns a temporary test directory where ffmpeg can read and write.
// The snap ffmpeg is confined and cannot see /tmp: in that case it is created under home.
func DirTemp(tb testing.TB) string {
	tb.Helper()
	ffmpeg, _ := Herramientas(tb)
	if !strings.HasPrefix(ffmpeg, "/snap/") {
		return tb.TempDir()
	}
	home, err := os.UserHomeDir()
	if err != nil {
		tb.Fatalf("testmedia: home directory: %v", err)
	}
	dir, err := os.MkdirTemp(home, "maku-test-*")
	if err != nil {
		tb.Fatalf("testmedia: creating temporary directory: %v", err)
	}
	tb.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}
