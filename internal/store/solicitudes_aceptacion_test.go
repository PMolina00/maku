package store

import (
	"errors"
	"sort"
	"testing"
)

// Helpers de los tests de aceptación de solicitudes.

func aceptacionCuenta(s *Store, usuario string) int64 {
	return ok(s.CrearCuenta(Cuenta{Usuario: usuario, Hash: "h", Rol: "usuario", Activa: true}))
}

func aceptacionSol(cuenta int64, kind string, tmdb int64, titulo string) Solicitud {
	return Solicitud{CuentaID: cuenta, Kind: kind, TMDBID: tmdb, Titulo: titulo, Anio: 2020,
		Poster: "/p.jpg", Estado: "pendiente", Motivo: ""}
}

func aceptacionIDs(l []Solicitud) []int64 {
	r := make([]int64, 0, len(l))
	for _, x := range l {
		r = append(r, x.ID)
	}
	return r
}

func aceptacionIgual(a, b []int64) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// CA-1: la tabla y el índice único parcial existen.
func TestAceptacionMigracion011(t *testing.T) {
	s := abrirTemp(t)
	for _, q := range []string{
		`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='solicitud'`,
		`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='solicitud_activa'`,
	} {
		var n int
		if err := s.db.QueryRow(q).Scan(&n); err != nil || n != 1 {
			t.Errorf("%s = %d, %v; quería 1", q, n, err)
		}
	}

}

// CA-2: crear, leer, id inexistente y duplicado activo.
func TestAceptacionCrearYLeerSolicitud(t *testing.T) {
	s := abrirTemp(t)
	c := aceptacionCuenta(s, "ana")
	in := aceptacionSol(c, "movie", 603, "Matrix")
	id, err := s.CrearSolicitud(in)
	if err != nil || id <= 0 {
		t.Fatalf("CrearSolicitud = %d, %v", id, err)
	}
	got, hay, err := s.SolicitudPorID(id)
	if err != nil || !hay {
		t.Fatalf("SolicitudPorID = %v, %v", hay, err)
	}
	if got.CuentaID != in.CuentaID || got.Kind != in.Kind || got.TMDBID != in.TMDBID || got.Titulo != in.Titulo ||
		got.Anio != in.Anio || got.Poster != in.Poster || got.Estado != in.Estado || got.Motivo != in.Motivo {
		t.Errorf("solicitud = %+v, quería %+v", got, in)
	}
	if _, hay, err := s.SolicitudPorID(id + 1000); hay || err != nil {
		t.Errorf("id inexistente: %v, %v", hay, err)
	}

	otra := aceptacionCuenta(s, "beto")
	_, err = s.CrearSolicitud(aceptacionSol(otra, "movie", 603, "Matrix"))
	if !errors.Is(err, ErrSolicitudRepetida) {
		t.Fatalf("err = %v, quería ErrSolicitudRepetida", err)
	}
	var n int
	s.db.QueryRow(`SELECT COUNT(*) FROM solicitud`).Scan(&n)
	if n != 1 {
		t.Errorf("filas = %d, quería 1", n)
	}
}

// CA-3: tras rechazar se puede volver a pedir el mismo título.
func TestAceptacionVolverAPedirTrasRechazo(t *testing.T) {
	s := abrirTemp(t)
	c := aceptacionCuenta(s, "ana")
	id1 := ok(s.CrearSolicitud(aceptacionSol(c, "show", 1399, "Serie")))
	if err := s.CambiarEstadoSolicitud(id1, "rechazada", "no"); err != nil {
		t.Fatal(err)
	}
	id2, err := s.CrearSolicitud(aceptacionSol(c, "show", 1399, "Serie"))
	if err != nil {
		t.Fatalf("segunda solicitud: %v", err)
	}
	if id2 == id1 || id2 <= 0 {
		t.Errorf("id2 = %d, id1 = %d; quería uno distinto", id2, id1)
	}
}

// CA-4: SolicitudActiva, SolicitudesDeCuenta, SolicitudesPorEstado y CambiarEstadoSolicitud.
func TestAceptacionConsultasSolicitudes(t *testing.T) {
	s := abrirTemp(t)
	a := aceptacionCuenta(s, "ana")
	b := aceptacionCuenta(s, "beto")

	// SolicitudActiva
	if _, hay, err := s.SolicitudActiva("movie", 1); hay || err != nil {
		t.Errorf("sin solicitudes: %v, %v", hay, err)
	}
	s1 := ok(s.CrearSolicitud(aceptacionSol(a, "movie", 1, "Uno")))
	s2 := ok(s.CrearSolicitud(aceptacionSol(a, "movie", 2, "Dos")))
	s3 := ok(s.CrearSolicitud(aceptacionSol(a, "show", 3, "Tres")))
	s4 := ok(s.CrearSolicitud(aceptacionSol(b, "show", 4, "Cuatro")))
	if x, hay, err := s.SolicitudActiva("movie", 1); !hay || err != nil || x.ID != s1 {
		t.Errorf("SolicitudActiva = %+v, %v, %v; quería id %d", x, hay, err, s1)
	}

	// SolicitudesDeCuenta: solo la cuenta, creada descendente.
	for id, creada := range map[int64]int64{s1: 100, s2: 300, s3: 200, s4: 400} {
		if _, err := s.db.Exec(`UPDATE solicitud SET creada=? WHERE id=?`, creada, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := aceptacionIDs(ok(s.SolicitudesDeCuenta(a))); !aceptacionIgual(got, []int64{s2, s3, s1}) {
		t.Errorf("SolicitudesDeCuenta(a) = %v, quería %v", got, []int64{s2, s3, s1})
	}

	// CambiarEstadoSolicitud y SolicitudesPorEstado.
	antes, _, _ := s.SolicitudPorID(s2)
	if err := s.CambiarEstadoSolicitud(s2, "enviada", "ok"); err != nil {
		t.Fatal(err)
	}
	if err := s.CambiarEstadoSolicitud(s3, "fallida", "caído"); err != nil {
		t.Fatal(err)
	}
	if err := s.CambiarEstadoSolicitud(s4, "rechazada", "no"); err != nil {
		t.Fatal(err)
	}
	despues, hay, err := s.SolicitudPorID(s2)
	if err != nil || !hay {
		t.Fatalf("SolicitudPorID: %v, %v", hay, err)
	}
	if despues.Estado != "enviada" || despues.Motivo != "ok" || despues.Actualizada < antes.Actualizada {
		t.Errorf("tras cambiar = %+v (antes %+v)", despues, antes)
	}
	got := aceptacionIDs(ok(s.SolicitudesPorEstado("enviada", "fallida")))
	sort.Slice(got, func(i, j int) bool { return got[i] < got[j] })
	if want := []int64{s2, s3}; !aceptacionIgual(got, want) {
		t.Errorf("SolicitudesPorEstado(enviada, fallida) = %v, quería %v", got, want)
	}
}

// CA-5: TituloPorTMDB solo devuelve títulos identificados.
func TestAceptacionTituloPorTMDB(t *testing.T) {
	s := abrirTemp(t)
	lib := ok(s.InsertarLibrary(Library{Kind: "movies", Root: "/m"}))
	casos := []struct {
		nombre string
		estado int
		tmdb   int64
		kind   string
		pideK  string
		pideT  int64
		quiere bool
	}{
		{"identificado", 1, 603, "movie", "movie", 603, true},
		{"no identificado", 0, 604, "movie", "movie", 604, false},
		{"fallido", 2, 605, "movie", "movie", 605, false},
		{"otro kind", 1, 606, "movie", "show", 606, false},
		{"inexistente", 1, 607, "movie", "movie", 999, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			tit := ok(s.InsertarTitle(Title{LibraryID: lib, Kind: c.kind, Name: c.nombre, Year: 2020}))
			if _, err := s.db.Exec(`UPDATE title SET meta_estado=?, tmdb_id=? WHERE id=?`, c.estado, c.tmdb, tit); err != nil {
				t.Fatal(err)
			}
			id, hay, err := s.TituloPorTMDB(c.pideK, c.pideT)
			if err != nil || hay != c.quiere {
				t.Fatalf("TituloPorTMDB = %d, %v, %v; ok esperado %v", id, hay, err, c.quiere)
			}
			if c.quiere && id != tit {
				t.Errorf("id = %d, quería %d", id, tit)
			}
		})
	}
}
