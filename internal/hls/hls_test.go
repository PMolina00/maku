package hls

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/playplan"
	"github.com/PMolina00/maku/internal/testmedia"
)

func TestMaster(t *testing.T) {
	p := playplan.Plan{Via: playplan.HLS, Codecs: "avc1.640028", Audios: []playplan.PlanAudio{
		{Codecs: "mp4a.40.2", Canales: 2, Lang: "jpn", Title: "Japonés", Default: true},
		{Codecs: "fLaC", Canales: 6, Lang: "eng"},
	}}
	esperado := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-INDEPENDENT-SEGMENTS
#EXT-X-MEDIA:TYPE=AUDIO,GROUP-ID="aud",NAME="Japonés",LANGUAGE="jpn",DEFAULT=YES,AUTOSELECT=YES,CHANNELS="2",URI="a0.m3u8"
#EXT-X-STREAM-INF:BANDWIDTH=8000000,CODECS="avc1.640028,mp4a.40.2",AUDIO="aud"
v.m3u8
`
	if g := Master(p, 8000000, -1); g != esperado {
		t.Errorf("master:\n%s\nesperado:\n%s", g, esperado)
	}
	// Sin default marcado el primero lo es; el título se sanea.
	p.Audios[0].Default, p.Audios[0].Title = false, "Dir \"cut\"\nX"
	if g := Master(p, 0, -1); !strings.Contains(g, `NAME="Dir cut X",LANGUAGE="jpn",DEFAULT=YES`) ||
		strings.Count(g, "DEFAULT=YES") != 1 || !strings.Contains(g, "BANDWIDTH=5000000") {
		t.Errorf("saneado o default:\n%s", g)
	}
	sin := Master(playplan.Plan{Codecs: "avc1.640028"}, 0, -1)
	if strings.Contains(sin, "EXT-X-MEDIA") || strings.Contains(sin, "AUDIO=") || !strings.Contains(sin, `CODECS="avc1.640028"`) {
		t.Errorf("sin audios:\n%s", sin)
	}
}

func TestMasterPistaElegida(t *testing.T) {
	p := playplan.Plan{Via: playplan.HLS, Codecs: "avc1.640028", Audios: []playplan.PlanAudio{
		{Codecs: "mp4a.40.2", Canales: 2, Default: true},
		{Codecs: "fLaC", Canales: 6},
	}}
	g := Master(p, 0, 1)
	if strings.Count(g, "EXT-X-MEDIA") != 1 || !strings.Contains(g, `URI="a1.m3u8"`) ||
		!strings.Contains(g, `CODECS="avc1.640028,fLaC"`) || strings.Contains(g, "mp4a") {
		t.Errorf("pista 1:\n%s", g)
	}
	if g := Master(p, 0, 0); !strings.Contains(g, `URI="a0.m3u8"`) || !strings.Contains(g, "mp4a.40.2") || strings.Contains(g, "fLaC") {
		t.Errorf("pista 0:\n%s", g)
	}
}

func TestMedia(t *testing.T) {
	g := Media([]float64{0, 3.621, 9.021}, 11, "a0")
	esperado := `#EXTM3U
#EXT-X-VERSION:7
#EXT-X-TARGETDURATION:6
#EXT-X-PLAYLIST-TYPE:VOD
#EXT-X-MAP:URI="a0/init.mp4"
#EXTINF:3.621,
a0/0.m4s
#EXTINF:5.400,
a0/1.m4s
#EXTINF:1.979,
a0/2.m4s
#EXT-X-ENDLIST
`
	if g != esperado {
		t.Errorf("media:\n%s", g)
	}
}

func TestIniciosAudio(t *testing.T) {
	if g := IniciosAudio(11, 6); !reflect.DeepEqual(g, []float64{0, 6}) {
		t.Errorf("got %v", g)
	}
	if g := IniciosAudio(0, 6); len(g) != 0 {
		t.Errorf("got %v", g)
	}
}

// mkcaja construye una caja MP4 a mano.
func mkcaja(tipo string, cuerpo ...[]byte) []byte {
	c := bytes.Join(cuerpo, nil)
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(c)))
	return append(append(b, tipo...), c...)
}

// moof construye un moof con un tfdt de la versión y valor dados.
func moof(ver byte, v uint64) []byte {
	var t []byte
	if ver == 1 {
		t = binary.BigEndian.AppendUint64([]byte{1, 0, 0, 0}, v)
	} else {
		t = binary.BigEndian.AppendUint32([]byte{0, 0, 0, 0}, uint32(v))
	}
	return mkcaja("moof", mkcaja("traf", mkcaja("tfhd", make([]byte, 8)), mkcaja("tfdt", t)))
}

func TestTfdtManual(t *testing.T) {
	for _, ver := range []byte{0, 1} {
		seg := append(append(moof(ver, 100), mkcaja("mdat", []byte{1, 2})...), moof(ver, 500)...)
		n := len(seg)
		if err := DesplazarTfdt(seg, 1000); err != nil || len(seg) != n {
			t.Fatalf("v%d: %v", ver, err)
		}
		if v, _ := PrimerTfdt(seg); v != 1100 {
			t.Errorf("v%d: primer tfdt %d", ver, v)
		}
		if ts, _ := tfdts(seg); binary.BigEndian.Uint32(ts[1][4:]) != 1500 && ver == 0 {
			t.Errorf("segundo moof sin desplazar")
		}
	}
	seg := moof(0, 0xfffffff0)
	if err := DesplazarTfdt(seg, 100); err == nil {
		t.Error("esperado error de desbordamiento v0")
	}
	if v, _ := PrimerTfdt(seg); v != 0xfffffff0 {
		t.Error("el desbordamiento no debe modificar el segmento")
	}
	if err := DesplazarTfdt(moof(1, 5)[:20], 1); err == nil {
		t.Error("esperado error con búfer truncado")
	}
	if err := DesplazarTfdt(mkcaja("mdat", nil), 1); err == nil {
		t.Error("esperado error sin tfdt")
	}
	if _, _, err := SepararInit(mkcaja("ftyp", []byte("isom"))); err == nil {
		t.Error("esperado error sin moov")
	}
	if _, _, err := SepararInit(mkcaja("moov", make([]byte, 8))[:12]); err == nil {
		t.Error("esperado error con moov truncado")
	}
	mdhd := mkcaja("mdhd", append([]byte{1, 0, 0, 0}, make([]byte, 16)...), []byte{0, 0, 0x03, 0xe8})
	init := mkcaja("moov", mkcaja("trak", mkcaja("mdia", mdhd)))
	if ts, err := Timescale(init); err != nil || ts != 1000 {
		t.Errorf("timescale v1 = %d, %v", ts, err)
	}
}

// tipos devuelve los tipos de caja de primer nivel de b.
func tipos(t *testing.T, b []byte) (r []string) {
	cs, err := cajas(b)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		r = append(r, c.tipo)
	}
	return r
}

// segmentos lanza la línea de vídeo de SP-3 (muxer segment) y devuelve el directorio.
func segmentos(t *testing.T, ff, f string, antes []string, inicio int, cortes string) string {
	dir := testmedia.DirTemp(t)
	args := append([]string{"-v", "error", "-y"}, antes...)
	args = append(args, "-i", f, "-map", "0:v:0", "-c", "copy", "-f", "segment", "-segment_times", cortes,
		"-segment_start_number", string(rune('0'+inicio)), "-segment_format", "mp4",
		"-segment_format_options", "movflags=frag_keyframe+empty_moov+default_base_moof", filepath.Join(dir, "s%d.mp4"))
	if out, err := exec.Command(ff, args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
	return dir
}

func TestCajasReales(t *testing.T) {
	ff, _ := testmedia.Herramientas(t)
	f := testmedia.MKVGOP(t)
	d0 := segmentos(t, ff, f, nil, 0, "3.611,7.211,9.011")
	b0, err := os.ReadFile(filepath.Join(d0, "s0.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	init, resto, err := SepararInit(b0)
	if err != nil || !bytes.HasPrefix(init, []byte{0, 0, 0}) || string(init[4:8]) != "ftyp" ||
		bytes.Contains(resto, []byte("moov")) || !bytes.Contains(init, []byte("moov")) {
		t.Fatalf("init mal separado: %v %v", tipos(t, init), err)
	}
	if r := tipos(t, resto)[0]; r != "moof" && r != "styp" {
		t.Errorf("el resto empieza por %s", r)
	}
	if ts, err := Timescale(init); err != nil || ts == 0 {
		t.Errorf("timescale %d, %v", ts, err)
	}
	t.Logf("segmento muxer segment: %v", tipos(t, b0))

	// Un moof por GOP: un segmento con varios moof (sin cortes) los desplaza todos.
	dm := segmentos(t, ff, f, nil, 0, "1000000")
	bm, _ := os.ReadFile(filepath.Join(dm, "s0.mp4"))
	_, rm, _ := SepararInit(bm)
	antes, _ := tfdts(rm)
	ini := make([]uint64, len(antes))
	for i, a := range antes {
		ini[i] = uint64(binary.BigEndian.Uint32(a[4:]))
	}
	n := len(rm)
	if err := DesplazarTfdt(rm, 90000); err != nil || len(rm) != n || len(antes) < 2 {
		t.Fatalf("desplazar: %v (%d tfdt)", err, len(antes))
	}
	for i, a := range antes {
		if a[0] == 0 && uint64(binary.BigEndian.Uint32(a[4:])) != ini[i]+90000 {
			t.Errorf("tfdt %d sin desplazar", i)
		}
	}
	p0, _ := PrimerTfdt(resto)
	if err := DesplazarTfdt(resto, 12345); err != nil {
		t.Fatal(err)
	}
	if p1, _ := PrimerTfdt(resto); p1 != p0+12345 {
		t.Errorf("primer tfdt %d, esperado %d", p1, p0+12345)
	}

	// Init de otro arranque de ffmpeg (reiniciado con -ss en el keyframe 3,621).
	d2 := segmentos(t, ff, f, []string{"-ss", "3.821", "-copyts"}, 2, "7.211,9.011")
	b2, err := os.ReadFile(filepath.Join(d2, "s2.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	init2, _, err := SepararInit(b2)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("init de s0 == init de s2 (otro arranque): %v", bytes.Equal(init, init2))

	// Segmento de audio del muxer hls.
	da := testmedia.DirTemp(t)
	out, err := exec.Command(ff, "-v", "error", "-y", "-i", f, "-map", "0:a:0", "-c", "copy", "-f", "hls",
		"-hls_segment_type", "fmp4", "-hls_playlist_type", "vod", "-hls_time", "6", "-hls_fmp4_init_filename",
		"init.mp4", "-hls_segment_filename", filepath.Join(da, "s%d.m4s"), filepath.Join(da, "p.m3u8")).CombinedOutput()
	if err != nil {
		t.Fatalf("ffmpeg audio: %v\n%s", err, out)
	}
	ba, _ := os.ReadFile(filepath.Join(da, "s0.m4s"))
	ia, _ := os.ReadFile(filepath.Join(da, "init.mp4"))
	t.Logf("segmento muxer hls: %v; init.mp4: %v", tipos(t, ba), tipos(t, ia))
}

func TestSoloFragmentos(t *testing.T) {
	m1, d1, m2 := moof(0, 1), mkcaja("mdat", []byte("ab")), moof(0, 2)
	seg := bytes.Join([][]byte{mkcaja("ftyp", []byte("isom")), mkcaja("styp"), mkcaja("moov"), m1, d1,
		mkcaja("sidx"), m2, mkcaja("mdat", []byte("c")), mkcaja("mfra")}, nil)
	r, err := SoloFragmentos(seg)
	if err != nil {
		t.Fatal(err)
	}
	if got := tipos(t, r); !reflect.DeepEqual(got, []string{"moof", "mdat", "moof", "mdat"}) {
		t.Fatalf("cajas = %v", got)
	}
	r[len(r)-1] = 'z' // es una copia: no toca el original
	if seg[len(seg)-9] == 'z' || bytes.Contains(seg, []byte("z")) {
		t.Fatal("SoloFragmentos debe devolver una copia")
	}
	if _, err := SoloFragmentos(mkcaja("ftyp")); err == nil {
		t.Fatal("sin moof debe fallar")
	}
}
