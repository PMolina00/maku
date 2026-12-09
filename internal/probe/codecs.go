package probe

import (
	"fmt"
	"strings"
)

// audioFijo: audio codecs whose string does not depend on the profile.
// MP3: "mp3" is chosen instead of "mp4a.40.34" because it is the identifier Chrome and Firefox
// accept in MediaSource for MP3 inside fMP4 (audio/mp4; codecs="mp3"); "mp4a.40.34"
// is the MPEG-1 audio object type of MPEG-4 Systems and is not reliably supported.
var audioFijo = map[string]string{
	"opus": "opus", "flac": "fLaC", "eac3": "ec-3", "ac3": "ac-3", "mp3": "mp3",
}

// perfilAAC maps the ffprobe profile to the MPEG-4 Audio object type.
var perfilAAC = map[string]string{"LC": "mp4a.40.2", "HE-AAC": "mp4a.40.5", "HE-AACv2": "mp4a.40.29"}

// perfilH264: profile_idc and the constraints byte (constraint_set flags).
var perfilH264 = map[string][2]int{
	"Baseline": {66, 0}, "Constrained Baseline": {66, 0x40}, "Main": {77, 0},
	"Extended": {88, 0}, "High": {100, 0}, "High 10": {110, 0},
	"High 4:2:2": {122, 0}, "High 4:4:4 Predictive": {244, 0},
}

// perfilHEVC: profile_idc and the profile's compatibility flags (hex).
var perfilHEVC = map[string][2]int{"Main": {1, 6}, "Main 10": {2, 4}}

// perfilAV1: seq_profile value.
var perfilAV1 = map[string]int{"Main": 0, "High": 1, "Professional": 2}

// Codecs returns the stream's RFC 6381 CODECS string (video or audio).
func Codecs(s Stream) (string, error) {
	switch s.Codec {
	case "h264":
		p, ok := perfilH264[s.Perfil]
		if !ok {
			return "", fmt.Errorf("probe: H.264 profile %q not supported", s.Perfil)
		}
		return fmt.Sprintf("avc1.%02X%02X%02X", p[0], p[1], s.Nivel), nil
	case "hevc":
		p, ok := perfilHEVC[s.Perfil]
		if !ok {
			return "", fmt.Errorf("probe: HEVC profile %q not supported", s.Perfil)
		}
		// Main tier ("L") and no constraints ("B0"): ffprobe exposes nothing more. hvc1 is the
		// tag Safari requires and ffmpeg writes with -tag:v hvc1.
		return fmt.Sprintf("hvc1.%d.%X.L%d.B0", p[0], p[1], s.Nivel), nil
	case "av1":
		p, ok := perfilAV1[s.Perfil]
		if !ok || s.Bits == 0 {
			return "", fmt.Errorf("probe: AV1 profile %q (bits %d) not supported", s.Perfil, s.Bits)
		}
		// Level = seq_level_idx; Main tier ("M").
		return fmt.Sprintf("av01.%d.%02dM.%02d", p, s.Nivel, s.Bits), nil
	case "aac":
		if c, ok := perfilAAC[s.Perfil]; ok {
			return c, nil
		}
		return "", fmt.Errorf("probe: AAC profile %q not supported", s.Perfil)
	}
	if c, ok := audioFijo[strings.ToLower(s.Codec)]; ok {
		return c, nil
	}
	return "", fmt.Errorf("probe: codec %q has no CODECS string", s.Codec)
}
