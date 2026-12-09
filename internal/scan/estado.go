package scan

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Scan cycle phases, as published by Estado.
const (
	FaseInactivo    = "inactivo"
	FaseRecorriendo = "recorriendo"
	FasePreparando  = "preparando"
	FaseSubtitulos  = "subtitulos"
)

const maxUltimosErrores = 10

// ErrorArchivo is a failure on a single file during the cycle.
type ErrorArchivo struct{ Archivo, Error string }

// Estado is a snapshot of the running scan cycle (or the last finished one).
type Estado struct {
	Fase           string    // inactivo | recorriendo | preparando | subtitulos
	Inicio, Fin    time.Time // of the last cycle; Fin is zero while running
	Resumen        Resumen   // of the last walk
	Total, Hechos  int       // progress of the current phase (preparando or subtitulos)
	ArchivoActual  string    // path relative to the root, or base name
	Errores        int       // errors in the cycle
	UltimosErrores []ErrorArchivo
}

// rastro holds the Estado behind a mutex. All its methods accept a nil receiver.
type rastro struct {
	mu     sync.Mutex
	raices []string
	e      Estado
}

func (r *rastro) foto() Estado {
	if r == nil {
		return Estado{Fase: FaseInactivo}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	e := r.e
	if e.Fase == "" {
		e.Fase = FaseInactivo
	}
	e.UltimosErrores = append([]ErrorArchivo(nil), e.UltimosErrores...)
	return e
}

func (r *rastro) cambiar(f func(e *Estado)) {
	if r != nil {
		r.mu.Lock()
		f(&r.e)
		r.mu.Unlock()
	}
}

func (r *rastro) inicioCiclo() {
	r.cambiar(func(e *Estado) { *e = Estado{Fase: FaseRecorriendo, Inicio: time.Now(), Resumen: e.Resumen} })
}

func (r *rastro) finCiclo() {
	r.cambiar(func(e *Estado) {
		e.Fase, e.Fin, e.ArchivoActual, e.Total, e.Hechos = FaseInactivo, time.Now(), "", 0, 0
	})
}

func (r *rastro) resumen(s Resumen) { r.cambiar(func(e *Estado) { e.Resumen = s }) }

func (r *rastro) fase(f string, total int) {
	r.cambiar(func(e *Estado) { e.Fase, e.Total, e.Hechos, e.ArchivoActual = f, total, 0, "" })
}

func (r *rastro) actual(ruta string) {
	r.cambiar(func(e *Estado) { e.ArchivoActual = r.nombre(ruta) })
}

func (r *rastro) hecho() { r.cambiar(func(e *Estado) { e.Hechos++ }) }

func (r *rastro) fallo(ruta string, err error) {
	r.cambiar(func(e *Estado) {
		e.Errores++
		e.UltimosErrores = append(e.UltimosErrores, ErrorArchivo{r.nombre(ruta), err.Error()})
		if n := len(e.UltimosErrores); n > maxUltimosErrores {
			e.UltimosErrores = e.UltimosErrores[n-maxUltimosErrores:]
		}
	})
}

// nombre returns the path relative to the root containing it, or the base name.
func (r *rastro) nombre(ruta string) string {
	for _, raiz := range r.raices {
		if rel, err := filepath.Rel(raiz, ruta); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return filepath.Base(ruta)
}
