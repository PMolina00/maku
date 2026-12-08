//go:build linux

package web

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/PMolina00/maku/internal/web/ui"
)

// umbralSistema es el porcentaje desde el que CPU y RAM pasan a precaución.
const umbralSistema = 85

// lecturaSis es una lectura de contadores acumulados, para sacar tasas por diferencia.
type lecturaSis struct {
	t              time.Time
	cpuTotal, cpuI uint64
	iface          string
	tx             uint64
}

// telemetria guarda la lectura anterior; no hay goroutine: se mide cuando alguien consulta el panel.
type telemetria struct {
	mu     sync.Mutex
	previa *lecturaSis
	ultima []ui.MedidorVista
}

var sistema telemetria

// medidoresSistema lee /proc y devuelve los medidores de CPU, RAM y red de salida.
func medidoresSistema() []ui.MedidorVista {
	leer := func(p string) string { b, _ := os.ReadFile(p); return string(b) }
	return sistema.medir(leer("/proc/stat"), leer("/proc/meminfo"), leer("/proc/loadavg"), leer("/proc/net/dev"), time.Now())
}

// medir calcula los medidores a partir del contenido de los archivos de /proc y la hora de la lectura.
func (s *telemetria) medir(stat, mem, carga, red string, ahora time.Time) []ui.MedidorVista {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.previa != nil && ahora.Sub(s.previa.t) < time.Second && s.ultima != nil {
		return s.ultima // consultas casi simultáneas: se reutiliza el cálculo
	}
	total, ocioso, _ := parseStat(stat)
	iface, tx := parseNetDev(red)
	cpu := ui.MedidorVista{Clave: "cpu", Etiqueta: "CPU", Lectura: "—", Pct: -1}
	net := ui.MedidorVista{Clave: "red", Etiqueta: "Red de salida", Lectura: "—", Pct: -1}
	if p := s.previa; p != nil {
		if dt := total - p.cpuTotal; total > p.cpuTotal && dt > 0 {
			pct := int(min(100, (dt-(ocioso-p.cpuI))*100/dt))
			cpu.Lectura, cpu.Pct, cpu.Precaucion = fmt.Sprintf("%d %%", pct), pct, pct >= umbralSistema
		}
		if seg := ahora.Sub(p.t).Seconds(); p.iface == iface && iface != "" && tx >= p.tx && seg > 0 {
			net.Lectura = bitsTexto(float64(tx-p.tx) * 8 / seg)
		}
	}
	if l := primerCampo(carga); l != "" {
		cpu.Lectura += " · carga " + l
	}
	ram := ui.MedidorVista{Clave: "ram", Etiqueta: "Memoria", Lectura: "—", Pct: -1}
	if tot, disp, ok := parseMeminfo(mem); ok && tot > 0 {
		usado := tot - min(disp, tot)
		ram.Pct = int(usado * 100 / tot)
		ram.Precaucion = ram.Pct >= umbralSistema
		ram.Lectura = bytesTexto(int64(usado)) + " / " + bytesTexto(int64(tot))
	}
	s.previa = &lecturaSis{t: ahora, cpuTotal: total, cpuI: ocioso, iface: iface, tx: tx}
	s.ultima = []ui.MedidorVista{cpu, ram, net}
	return s.ultima
}

func primerCampo(s string) string {
	if f := strings.Fields(s); len(f) > 0 {
		return f[0]
	}
	return ""
}

// parseStat lee la línea "cpu" de /proc/stat: total de jiffies y los ociosos (idle + iowait).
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
			if i < 8 { // user..steal; guest ya va dentro de user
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

// parseMeminfo devuelve MemTotal y MemAvailable en bytes.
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

// parseNetDev elige la interfaz (que no sea lo) con más tráfico acumulado y devuelve sus bytes transmitidos.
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

// bitsTexto formatea bits por segundo ("850 kb/s", "1.2 Mb/s").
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
