//go:build linux

package web

import (
	"context"
	"strings"
	"testing"
	"time"
)

const statA = "cpu  100 0 100 700 100 0 0 0 0 0\ncpu0 100 0 100 700 100 0 0 0 0 0\n"
const statB = "cpu  200 0 200 800 100 0 0 0 0 0\n" // +200 busy, +100 idle
const memTxt = "MemTotal:        4000000 kB\nMemFree:          100000 kB\nMemAvailable:     400000 kB\n"
const netA = "Inter-|   Rx    |  Tx\n face |bytes packets errs drop fifo frame compressed multicast|bytes packets errs drop fifo colls carrier compressed\n    lo: 9999999 10 0 0 0 0 0 0 9999999 10 0 0 0 0 0 0\n  eth0: 1000 10 0 0 0 0 0 0 1000 10 0 0 0 0 0 0\n"
const netB = "    lo: 9999999 10 0 0 0 0 0 0 9999999 10 0 0 0 0 0 0\n  eth0: 5000 10 0 0 0 0 0 0 126000 10 0 0 0 0 0 0\n"

func TestParsersProc(t *testing.T) {
	if tot, oc, ok := parseStat(statA); !ok || tot != 1000 || oc != 800 {
		t.Errorf("parseStat = %d %d %v", tot, oc, ok)
	}
	if tot, disp, ok := parseMeminfo(memTxt); !ok || tot != 4000000<<10 || disp != 400000<<10 {
		t.Errorf("parseMeminfo = %d %d %v", tot, disp, ok)
	}
	if ifc, tx := parseNetDev(netA); ifc != "eth0" || tx != 1000 {
		t.Errorf("parseNetDev = %q %d", ifc, tx)
	}
}

func TestMedirTasasPorDiferencia(t *testing.T) {
	var s telemetria
	t0 := time.Unix(1000, 0)
	m := s.medir(context.Background(), statA, memTxt, "0.52 0.4 0.3 1/100 5", netA, t0)
	if m[0].Lectura != "— · load 0.52" || m[2].Lectura != "—" {
		t.Errorf("the first reading must not have a rate: %q %q", m[0].Lectura, m[2].Lectura)
	}
	if m[1].Pct != 90 || !m[1].Precaucion {
		t.Errorf("RAM = %+v", m[1])
	}
	m = s.medir(context.Background(), statB, memTxt, "0.60 0 0 1/1 1", netB, t0.Add(10*time.Second))
	if !strings.HasPrefix(m[0].Lectura, "66%") || m[0].Precaucion {
		t.Errorf("CPU = %+v", m[0])
	}
	if m[2].Lectura != "100 kb/s" { // 125000 B in 10 s = 100 kb/s
		t.Errorf("network = %q", m[2].Lectura)
	}
}

func TestAdminEstadoIncluyeMedidoresDeSistema(t *testing.T) {
	var pedidos int
	srv, ck, _ := entornoAdmin(t, &pedidos)
	_, cuerpo := pedir(t, srv.URL+"/api/admin/estado", ck, "")
	for _, k := range []string{`"cpu":`, `"ram":`, `"red":`} {
		if !strings.Contains(cuerpo, k) {
			t.Errorf("the state does not include %s: %q", k, cuerpo)
		}
	}
}
