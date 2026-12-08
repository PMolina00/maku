package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// dispAlm es un almacén en memoria con una solicitud enviada de la película 100.
type dispAlm struct {
	estado  string
	errList error
}

func (a *dispAlm) CrearSolicitud(store.Solicitud) (int64, error) { return 0, nil }
func (a *dispAlm) SolicitudPorID(int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, nil
}
func (a *dispAlm) SolicitudActiva(string, int64) (store.Solicitud, bool, error) {
	return store.Solicitud{}, false, nil
}
func (a *dispAlm) SolicitudesPorEstado(...string) ([]store.Solicitud, error) {
	if a.errList != nil {
		return nil, a.errList
	}
	if a.estado != "enviada" {
		return nil, nil
	}
	return []store.Solicitud{{ID: 1, Kind: "movie", TMDBID: 100, Estado: "enviada"}}, nil
}
func (a *dispAlm) CambiarEstadoSolicitud(_ int64, estado, _ string) error {
	a.estado = estado
	return nil
}
func (a *dispAlm) TituloPorTMDB(string, int64) (int64, bool, error) { return 1, true, nil }

type dispCat struct{}

func (dispCat) Detalle(context.Context, string, int64) (store.Meta, error) { return store.Meta{}, nil }
func (dispCat) IDsExternos(context.Context, string, int64) (string, int64, error) {
	return "", 0, nil
}

// CA-4: tras la identificación la solicitud enviada pasa a disponible; con servicio nil solo se identifica.
func TestEncadenarDisponibles(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil))
	alm := &dispAlm{estado: "enviada"}
	identificado := false
	previa := func(context.Context) { identificado = true }

	encadenarDisponibles(previa, solicitud.Nuevo(alm, dispCat{}, nil, nil), logger)(context.Background())
	if !identificado || alm.estado != "disponible" {
		t.Fatalf("identificado = %v, estado = %q; quería true y disponible", identificado, alm.estado)
	}

	identificado = false
	encadenarDisponibles(previa, nil, logger)(context.Background())
	if !identificado {
		t.Fatal("con servicio nil no se ejecutó la identificación")
	}
}

// CA-5: un fallo del almacén se registra y no se propaga.
func TestEncadenarDisponiblesRegistraError(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	alm := &dispAlm{errList: errors.New("fallo simulado")}

	encadenarDisponibles(func(context.Context) {}, solicitud.Nuevo(alm, dispCat{}, nil, nil), logger)(context.Background())
	if !strings.Contains(buf.String(), "fallo simulado") {
		t.Fatalf("el log no contiene el error: %q", buf.String())
	}
}
