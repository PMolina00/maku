package probe

import (
	"fmt"
	"strings"
)

// audioFijo: códecs de audio cuya cadena no depende del perfil.
// MP3: se elige "mp3" y no "mp4a.40.34" porque es el identificador que Chrome y Firefox
// aceptan en MediaSource para MP3 dentro de fMP4 (audio/mp4; codecs="mp3"); "mp4a.40.34"
// es el object type MPEG-1 audio de MPEG-4 Systems y no está soportado de forma fiable.
var audioFijo = map[string]string{
	"opus": "opus", "flac": "fLaC", "eac3": "ec-3", "ac3": "ac-3", "mp3": "mp3",
}

// perfilAAC mapea el perfil de ffprobe al object type de MPEG-4 Audio.
var perfilAAC = map[string]string{"LC": "mp4a.40.2", "HE-AAC": "mp4a.40.5", "HE-AACv2": "mp4a.40.29"}

// perfilH264: profile_idc y byte de restricciones (constraint_set flags).
var perfilH264 = map[string][2]int{
	"Baseline": {66, 0}, "Constrained Baseline": {66, 0x40}, "Main": {77, 0},
	"Extended": {88, 0}, "High": {100, 0}, "High 10": {110, 0},
	"High 4:2:2": {122, 0}, "High 4:4:4 Predictive": {244, 0},
}

// perfilHEVC: profile_idc y flags de compatibilidad (hex) del perfil.
var perfilHEVC = map[string][2]int{"Main": {1, 6}, "Main 10": {2, 4}}

// perfilAV1: valor de seq_profile.
var perfilAV1 = map[string]int{"Main": 0, "High": 1, "Professional": 2}

// Codecs devuelve la cadena CODECS RFC 6381 del stream (vídeo o audio).
func Codecs(s Stream) (string, error) {
	switch s.Codec {
	case "h264":
		p, ok := perfilH264[s.Perfil]
		if !ok {
			return "", fmt.Errorf("probe: perfil H.264 %q no soportado", s.Perfil)
		}
		return fmt.Sprintf("avc1.%02X%02X%02X", p[0], p[1], s.Nivel), nil
	case "hevc":
		p, ok := perfilHEVC[s.Perfil]
		if !ok {
			return "", fmt.Errorf("probe: perfil HEVC %q no soportado", s.Perfil)
		}
		// Tier Main ("L") y sin restricciones ("B0"): ffprobe no expone más. hvc1 es la
		// etiqueta que Safari exige y que ffmpeg escribe con -tag:v hvc1.
		return fmt.Sprintf("hvc1.%d.%X.L%d.B0", p[0], p[1], s.Nivel), nil
	case "av1":
		p, ok := perfilAV1[s.Perfil]
		if !ok || s.Bits == 0 {
			return "", fmt.Errorf("probe: perfil AV1 %q (bits %d) no soportado", s.Perfil, s.Bits)
		}
		// Nivel = seq_level_idx; tier Main ("M").
		return fmt.Sprintf("av01.%d.%02dM.%02d", p, s.Nivel, s.Bits), nil
	case "aac":
		if c, ok := perfilAAC[s.Perfil]; ok {
			return c, nil
		}
		return "", fmt.Errorf("probe: perfil AAC %q no soportado", s.Perfil)
	}
	if c, ok := audioFijo[strings.ToLower(s.Codec)]; ok {
		return c, nil
	}
	return "", fmt.Errorf("probe: códec %q sin cadena CODECS", s.Codec)
}
