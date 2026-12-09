package web

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PMolina00/maku/internal/meta"
	"github.com/PMolina00/maku/internal/solicitud"
	"github.com/PMolina00/maku/internal/store"
)

// destacadosFalso builds destacados with a fake TMDB of nPelis movies (id 1..) and nSeries series (id 101..).
func destacadosFalso(t *testing.T, nPelis, nSeries int) (*destacados, *store.Store, *atomic.Int32, *atomic.Int32, *time.Time) {
	t.Helper()
	var peticiones, estado atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticiones.Add(1)
		if c := int(estado.Load()); c != 0 {
			http.Error(w, "failure", c)
			return
		}
		var res []map[string]any
		for i := 1; i <= nPelis; i++ {
			res = append(res, map[string]any{"media_type": "movie", "id": i, "title": fmt.Sprint("P", i)})
		}
		for i := 1; i <= nSeries; i++ {
			res = append(res, map[string]any{"media_type": "tv", "id": 100 + i, "name": fmt.Sprint("S", i)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": res})
	}))
	t.Cleanup(ts.Close)
	st, err := store.Abrir(t.TempDir() + "/d.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	d := Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st,
		TMDB:        &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()},
		Solicitudes: solicitud.Nuevo(st, catalogoP38{}, agregadorP35{}, agregadorP35{}),
	}
	c := nuevosDestacados(d)
	ahora := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.ahora = func() time.Time { return ahora }
	return c, st, &peticiones, &estado, &ahora
}

func TestDestacadosCache(t *testing.T) {
	c, _, peticiones, estado, ahora := destacadosFalso(t, 1, 1)
	ctx := t.Context()
	c.filas(ctx)
	c.filas(ctx)
	if n := peticiones.Load(); n != 1 {
		t.Fatalf("%d requests, want 1", n)
	}
	*ahora = ahora.Add(ttlDestacados + time.Minute)
	c.filas(ctx)
	if n := peticiones.Load(); n != 2 {
		t.Fatalf("past the TTL: %d requests, want 2", n)
	}

	c, _, peticiones, estado, ahora = destacadosFalso(t, 1, 1)
	estado.Store(500)
	if f := c.filas(ctx); len(f) != 0 {
		t.Fatalf("with error: %d rows", len(f))
	}
	estado.Store(0)
	// The failure is remembered: no retry until esperaFallo passes.
	*ahora = ahora.Add(esperaFalloDestacados - time.Second)
	if f := c.filas(ctx); len(f) != 0 || peticiones.Load() != 1 {
		t.Fatalf("within the wait after the error: %d rows, %d requests", len(f), peticiones.Load())
	}
	*ahora = ahora.Add(2 * time.Second)
	if f := c.filas(ctx); len(f) != 2 || peticiones.Load() != 2 {
		t.Fatalf("after the error: %d rows, %d requests", len(f), peticiones.Load())
	}
	// With data already known, a failure while refreshing it keeps showing the previous data.
	*ahora = ahora.Add(ttlDestacados + time.Minute)
	estado.Store(500)
	if f := c.filas(ctx); len(f) != 2 || peticiones.Load() != 3 {
		t.Fatalf("failure on refresh: %d rows, %d requests", len(f), peticiones.Load())
	}
}

// With a hung TMDB each visit waits at most the limit, there is a single call in flight
// and the other visits receive the last known data without waiting.
func TestDestacadosTMDBColgado(t *testing.T) {
	var peticiones, colgar atomic.Int32
	llego, soltar := make(chan struct{}, 8), make(chan struct{})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticiones.Add(1)
		if colgar.Load() == 1 {
			llego <- struct{}{}
			select {
			case <-soltar:
			case <-r.Context().Done():
				return
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"results": []map[string]any{
			{"media_type": "movie", "id": 1, "title": "P1"}, {"media_type": "tv", "id": 101, "name": "S1"}}})
	}))
	t.Cleanup(ts.Close)
	var una sync.Once
	t.Cleanup(func() { una.Do(func() { close(soltar) }) })
	st, err := store.Abrir(t.TempDir() + "/d.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Cerrar() })
	c := nuevosDestacados(Deps{
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)), Store: st,
		TMDB:        &meta.Cliente{Base: ts.URL, BaseImg: ts.URL, Clave: "K", Idioma: "es-MX", HTTP: ts.Client()},
		Solicitudes: solicitud.Nuevo(st, catalogoP38{}, agregadorP35{}, agregadorP35{}),
	})
	ahora := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c.ahora = func() time.Time { return ahora }
	c.tope = 50 * time.Millisecond
	ctx := t.Context()

	// Without data and a hung TMDB: the visit returns when the limit expires; later ones do not call again.
	colgar.Store(1)
	inicio := time.Now()
	for i := 0; i < 3; i++ {
		if f := c.filas(ctx); len(f) != 0 {
			t.Fatalf("visit %d with a hung TMDB: %d rows", i, len(f))
		}
	}
	if d := time.Since(inicio); d > 2*time.Second {
		t.Fatalf("three visits with a hung TMDB took %v", d)
	}
	if n := peticiones.Load(); n != 1 {
		t.Fatalf("%d TMDB requests, want 1 (the failure is remembered)", n)
	}

	// After the wait, it retries and the data is stored.
	colgar.Store(0)
	ahora = ahora.Add(esperaFalloDestacados + time.Second)
	if f := c.filas(ctx); len(f) != 2 {
		t.Fatalf("after the wait: %d rows", len(f))
	}

	// Once the TTL expires, a call in flight does not make other visits wait: they receive the last known data.
	ahora = ahora.Add(ttlDestacados + time.Minute)
	colgar.Store(1)
	c.tope = time.Minute
	for len(llego) > 0 { // notices from the first part
		<-llego
	}
	hecha := make(chan int, 1)
	go func() { hecha <- len(c.filas(ctx)) }()
	select {
	case <-llego:
	case <-time.After(3 * time.Second):
		t.Fatal("the refresh did not reach TMDB")
	}
	if f := c.filas(ctx); len(f) != 2 {
		t.Fatalf("during the refresh: %d rows, want the 2 known", len(f))
	}
	if n := peticiones.Load(); n != 3 {
		t.Fatalf("%d requests, want 3 (a single one in flight)", n)
	}
	una.Do(func() { close(soltar) })
	if n := <-hecha; n != 2 {
		t.Fatalf("the visit that refreshed got %d rows", n)
	}
}

func TestDestacadosExclusiones(t *testing.T) {
	c, st, _, _, _ := destacadosFalso(t, 12, 2)
	cuenta, err := st.CrearCuenta(store.Cuenta{Usuario: "ana", Hash: "x", Rol: "usuario", Solicitar: true, Activa: true, Creada: 1})
	if err != nil {
		t.Fatal(err)
	}
	lib, _ := st.InsertarLibrary(store.Library{Kind: "movie", Root: "/d"})
	ficha, err := st.InsertarTitle(store.Title{LibraryID: lib, Kind: "movie", Name: "X", Year: 2000})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.GuardarMeta(store.Meta{TitleID: ficha, TmdbID: 1, Titulo: "X"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	pedir := func(kind string, id int64) {
		if _, err := st.CrearSolicitud(store.Solicitud{CuentaID: cuenta, Kind: kind, TMDBID: id, Titulo: "T", Estado: "pendiente"}); err != nil {
			t.Fatal(err)
		}
	}
	pedir("movie", 2)
	filas := c.filas(t.Context())
	if len(filas) != 2 || filas[0].Titulo != "Trending movies" || filas[1].Titulo != "Trending series" {
		t.Fatalf("unexpected rows: %+v", filas)
	}
	if n := len(filas[0].Resultados); n != 10 {
		t.Errorf("movies: %d, want 10", n)
	}
	for _, r := range filas[0].Resultados {
		if r.TMDBID == 1 || r.TMDBID == 2 {
			t.Errorf("movie %d should be excluded", r.TMDBID)
		}
	}
	pedir("show", 101)
	pedir("show", 102)
	if filas = c.filas(t.Context()); len(filas) != 1 {
		t.Errorf("with series excluded: %d rows, want 1", len(filas))
	}
}
