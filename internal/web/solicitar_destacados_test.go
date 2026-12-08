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

// destacadosFalso monta destacados con un TMDB falso de nPelis películas (id 1..) y nSeries series (id 101..).
func destacadosFalso(t *testing.T, nPelis, nSeries int) (*destacados, *store.Store, *atomic.Int32, *atomic.Int32, *time.Time) {
	t.Helper()
	var peticiones, estado atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		peticiones.Add(1)
		if c := int(estado.Load()); c != 0 {
			http.Error(w, "fallo", c)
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
		t.Fatalf("%d peticiones, quería 1", n)
	}
	*ahora = ahora.Add(ttlDestacados + time.Minute)
	c.filas(ctx)
	if n := peticiones.Load(); n != 2 {
		t.Fatalf("pasado el TTL: %d peticiones, quería 2", n)
	}

	c, _, peticiones, estado, ahora = destacadosFalso(t, 1, 1)
	estado.Store(500)
	if f := c.filas(ctx); len(f) != 0 {
		t.Fatalf("con error: %d filas", len(f))
	}
	estado.Store(0)
	// El fallo se recuerda: no se reintenta hasta que pasa esperaFallo.
	*ahora = ahora.Add(esperaFalloDestacados - time.Second)
	if f := c.filas(ctx); len(f) != 0 || peticiones.Load() != 1 {
		t.Fatalf("dentro de la espera tras el error: %d filas, %d peticiones", len(f), peticiones.Load())
	}
	*ahora = ahora.Add(2 * time.Second)
	if f := c.filas(ctx); len(f) != 2 || peticiones.Load() != 2 {
		t.Fatalf("tras el error: %d filas, %d peticiones", len(f), peticiones.Load())
	}
	// Con datos ya conocidos, un fallo al renovarlos sigue mostrando los anteriores.
	*ahora = ahora.Add(ttlDestacados + time.Minute)
	estado.Store(500)
	if f := c.filas(ctx); len(f) != 2 || peticiones.Load() != 3 {
		t.Fatalf("fallo al renovar: %d filas, %d peticiones", len(f), peticiones.Load())
	}
}

// D2: con TMDB colgado cada visita espera como mucho el tope, hay una sola llamada en vuelo
// y las demás visitas reciben lo último conocido sin esperar.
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

	// Sin datos y TMDB colgado: la visita vuelve al vencer el tope; las siguientes no vuelven a llamar.
	colgar.Store(1)
	inicio := time.Now()
	for i := 0; i < 3; i++ {
		if f := c.filas(ctx); len(f) != 0 {
			t.Fatalf("visita %d con TMDB colgado: %d filas", i, len(f))
		}
	}
	if d := time.Since(inicio); d > 2*time.Second {
		t.Fatalf("tres visitas con TMDB colgado tardaron %v", d)
	}
	if n := peticiones.Load(); n != 1 {
		t.Fatalf("%d peticiones a TMDB, quería 1 (el fallo se recuerda)", n)
	}

	// Pasada la espera, se reintenta y se guardan los datos.
	colgar.Store(0)
	ahora = ahora.Add(esperaFalloDestacados + time.Second)
	if f := c.filas(ctx); len(f) != 2 {
		t.Fatalf("tras la espera: %d filas", len(f))
	}

	// Vencido el TTL, una llamada en vuelo no hace esperar a las demás visitas: reciben lo último conocido.
	ahora = ahora.Add(ttlDestacados + time.Minute)
	colgar.Store(1)
	c.tope = time.Minute
	for len(llego) > 0 { // avisos de la primera parte
		<-llego
	}
	hecha := make(chan int, 1)
	go func() { hecha <- len(c.filas(ctx)) }()
	select {
	case <-llego:
	case <-time.After(3 * time.Second):
		t.Fatal("la renovación no llegó a TMDB")
	}
	if f := c.filas(ctx); len(f) != 2 {
		t.Fatalf("durante la renovación: %d filas, quería las 2 conocidas", len(f))
	}
	if n := peticiones.Load(); n != 3 {
		t.Fatalf("%d peticiones, quería 3 (una sola en vuelo)", n)
	}
	una.Do(func() { close(soltar) })
	if n := <-hecha; n != 2 {
		t.Fatalf("la visita que renovó obtuvo %d filas", n)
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
	if len(filas) != 2 || filas[0].Titulo != "Películas en tendencia" || filas[1].Titulo != "Series en tendencia" {
		t.Fatalf("filas inesperadas: %+v", filas)
	}
	if n := len(filas[0].Resultados); n != 10 {
		t.Errorf("películas: %d, quería 10", n)
	}
	for _, r := range filas[0].Resultados {
		if r.TMDBID == 1 || r.TMDBID == 2 {
			t.Errorf("película %d debería estar excluida", r.TMDBID)
		}
	}
	pedir("show", 101)
	pedir("show", 102)
	if filas = c.filas(t.Context()); len(filas) != 1 {
		t.Errorf("con las series excluidas: %d filas, quería 1", len(filas))
	}
}
