package store

import (
	"errors"
	"testing"
)

func solicitudDe(t *testing.T, s *Store, kind string, tmdb int64) (int64, Solicitud) {
	t.Helper()
	c := ok(s.CrearCuenta(Cuenta{Usuario: "ana", Hash: "h", Rol: "usuario", Activa: true}))
	return c, Solicitud{CuentaID: c, Kind: kind, TMDBID: tmdb, Titulo: "T", Estado: "pendiente"}
}

func TestCrearSolicitudRepetidaMismaCuenta(t *testing.T) {
	s := abrirTemp(t)
	_, in := solicitudDe(t, s, "movie", 1)
	ok(s.CrearSolicitud(in))
	if _, err := s.CrearSolicitud(in); !errors.Is(err, ErrSolicitudRepetida) {
		t.Errorf("err = %v, quería ErrSolicitudRepetida", err)
	}
}

func TestCrearSolicitudOtroError(t *testing.T) {
	s := abrirTemp(t)
	_, in := solicitudDe(t, s, "otro", 1)
	_, err := s.CrearSolicitud(in)
	if err == nil || errors.Is(err, ErrSolicitudRepetida) {
		t.Errorf("err = %v, quería un error distinto de ErrSolicitudRepetida", err)
	}
}

func TestSolicitudesPorEstadoSinArgumentos(t *testing.T) {
	s := abrirTemp(t)
	_, in := solicitudDe(t, s, "movie", 1)
	ok(s.CrearSolicitud(in))
	l, err := s.SolicitudesPorEstado()
	if err != nil || l == nil || len(l) != 0 {
		t.Errorf("SolicitudesPorEstado() = %v, %v; quería lista vacía", l, err)
	}
}

func TestCambiarEstadoSolicitudSinValidarTransicion(t *testing.T) {
	s := abrirTemp(t)
	_, in := solicitudDe(t, s, "show", 2)
	id := ok(s.CrearSolicitud(in))
	if err := s.CambiarEstadoSolicitud(id, "disponible", "listo"); err != nil {
		t.Fatal(err)
	}
	got, _, _ := s.SolicitudPorID(id)
	if got.Estado != "disponible" || got.Motivo != "listo" {
		t.Errorf("solicitud = %+v", got)
	}
}
