package scan

import (
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Fases del ciclo de escaneo, tal como las publica Estado.
const (
	FaseInactivo    = "inactivo"
	FaseRecorriendo = "recorriendo"
	FasePreparando  = "preparando"
	FaseSubtitulos  = "subtitulos"
)

const maxUltimosErrores = 10

// ErrorArchivo es un fallo de un archivo concreto durante el ciclo.
type ErrorArchivo struct{ Archivo, Error string }

// Estado es una foto del ciclo de escaneo en curso (o del último terminado).
type Estado struct {
	Fase           string    // inactivo | recorriendo | preparando | subtitulos
	Inicio, Fin    time.Time // del último ciclo; Fin es cero mientras corre
	Resumen        Resumen   // del último recorrido
	Total, Hechos  int       // avance de la fase en curso (preparando o subtitulos)
	ArchivoActual  string    // ruta relativa a la raíz, o nombre base
	Errores        int       // errores del ciclo
	UltimosErrores []ErrorArchivo
}

// rastro guarda el Estado bajo un mutex. Todos sus métodos admiten un receptor nil.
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

// nombre devuelve la ruta relativa a la raíz que la contiene, o el nombre base.
func (r *rastro) nombre(ruta string) string {
	for _, raiz := range r.raices {
		if rel, err := filepath.Rel(raiz, ruta); err == nil && !strings.HasPrefix(rel, "..") {
			return rel
		}
	}
	return filepath.Base(ruta)
}
