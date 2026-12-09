//go:build linux

package web

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/i18n"
	"github.com/PMolina00/maku/internal/web/ui"
)

// umbralSistema is the percentage from which CPU and RAM switch to caution.
const umbralSistema = 85

// lecturaSis is a reading of cumulative counters, used to derive rates by difference.
type lecturaSis struct {
	t              time.Time
	cpuTotal, cpuI uint64
	iface          string
	tx             uint64
}

// telemetria keeps the previous reading; there is no goroutine: it measures when someone queries the panel.
type telemetria struct {
	mu     sync.Mutex
	previa *lecturaSis
	ultima []ui.MedidorVista // unlabeled: labels and load are applied when returned
	carga  string
}

var sistema telemetria

// medidoresSistema reads /proc and returns the CPU, RAM and outbound network gauges.
func medidoresSistema(ctx context.Context) []ui.MedidorVista {
	leer := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	return sistema.medir(ctx, leer("/proc/stat"), leer("/proc/meminfo"), leer("/proc/loadavg"), leer("/proc/net/dev"), time.Now())
}

// medir computes the gauges from the contents of the /proc files and the reading time.
func (s *telemetria) medir(ctx context.Context, stat, mem, carga, red string, ahora time.Time) []ui.MedidorVista {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.previa != nil && ahora.Sub(s.previa.t) < time.Second && s.ultima != nil {
		return s.etiquetado(ctx) // nearly simultaneous queries: reuse the computation
	}
	total, ocioso, _ := parseStat(stat)
	iface, tx := parseNetDev(red)
	cpu := ui.MedidorVista{Clave: "cpu", Etiqueta: "CPU", Lectura: "—", Pct: -1}
	net := ui.MedidorVista{Clave: "red", Etiqueta: "", Lectura: "—", Pct: -1}
	if p := s.previa; p != nil {
		if dt := total - p.cpuTotal; total > p.cpuTotal && dt > 0 {
			pct := int(min(100, (dt-(ocioso-p.cpuI))*100/dt))
			cpu.Lectura, cpu.Pct, cpu.Precaucion = fmt.Sprintf("%d", pct), pct, pct >= umbralSistema
		}
		if seg := ahora.Sub(p.t).Seconds(); p.iface == iface && iface != "" && tx >= p.tx && seg > 0 {
			net.Lectura = bitsTexto(float64(tx-p.tx) * 8 / seg)
		}
	}
	ram := ui.MedidorVista{Clave: "ram", Etiqueta: "", Lectura: "—", Pct: -1}
	if tot, disp, ok := parseMeminfo(mem); ok && tot > 0 {
		usado := tot - min(disp, tot)
		ram.Pct = int(usado * 100 / tot)
		ram.Precaucion = ram.Pct >= umbralSistema
		ram.Lectura = bytesTexto(int64(usado)) + " / " + bytesTexto(int64(tot))
	}
	s.previa = &lecturaSis{t: ahora, cpuTotal: total, cpuI: ocioso, iface: iface, tx: tx}
	s.ultima = []ui.MedidorVista{cpu, ram, net}
	s.carga = primerCampo(carga)
	return s.etiquetado(ctx)
}

// etiquetado returns a copy of the last readings with the labels, the CPU percentage and the
// load in the locale of ctx. The caller holds s.mu.
func (s *telemetria) etiquetado(ctx context.Context) []ui.MedidorVista {
	out := append([]ui.MedidorVista(nil), s.ultima...)
	if out[0].Pct >= 0 {
		out[0].Lectura = i18n.T(ctx, "admin.meter.cpu_pct", out[0].Pct)
	}
	if s.carga != "" {
		out[0].Lectura += i18n.T(ctx, "admin.meter.load", s.carga)
	}
	out[1].Etiqueta = i18n.T(ctx, "admin.meter.memory")
	out[2].Etiqueta = i18n.T(ctx, "admin.meter.network")
	return out
}

func primerCampo(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// parseStat reads the "cpu" line of /proc/stat: total jiffies and idle ones (idle + iowait).
func parseStat(txt string) (total, ocioso uint64, ok bool) {
	for _, l := range strings.Split(txt, "\n") {
		f := strings.Fields(l)
		if len(f) < 6 || f[0] != "cpu" {
			continue
		}
		for i, v := range f[1:] {
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				return 0, 0, false
			}
			if i < 8 { // user..steal; guest is already inside user
				total += n
			}
			if i == 3 || i == 4 {
				ocioso += n
			}
		}
		return total, ocioso, true
	}
	return 0, 0, false
}

// parseMeminfo returns MemTotal and MemAvailable in bytes.
func parseMeminfo(txt string) (total, disponible uint64, ok bool) {
	var t, d bool
	for _, l := range strings.Split(txt, "\n") {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		n, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			continue
		}
		switch f[0] {
		case "MemTotal:":
			total, t = n<<10, true
		case "MemAvailable:":
			disponible, d = n<<10, true
		}
	}
	return total, disponible, t && d
}

// parseNetDev picks the interface (other than lo) with the most accumulated traffic and returns its transmitted bytes.
func parseNetDev(txt string) (iface string, tx uint64) {
	var mejor uint64
	for _, l := range strings.Split(txt, "\n") {
		nombre, resto, ok := strings.Cut(l, ":")
		nombre = strings.TrimSpace(nombre)
		f := strings.Fields(resto)
		if !ok || nombre == "lo" || len(f) < 9 {
			continue
		}
		rx, e1 := strconv.ParseUint(f[0], 10, 64)
		t, e2 := strconv.ParseUint(f[8], 10, 64)
		if e1 != nil || e2 != nil {
			continue
		}
		if iface == "" || rx+t > mejor {
			iface, tx, mejor = nombre, t, rx+t
		}
	}
	return iface, tx
}

// bitsTexto formats bits per second ("850 kb/s", "1.2 Mb/s").
func bitsTexto(b float64) string {
	switch {
	case b >= 1e9:
		return fmt.Sprintf("%.1f Gb/s", b/1e9)
	case b >= 1e6:
		return fmt.Sprintf("%.1f Mb/s", b/1e6)
	case b >= 1e3:
		return fmt.Sprintf("%.0f kb/s", b/1e3)
	}
	return fmt.Sprintf("%.0f b/s", b)
}
