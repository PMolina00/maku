package store

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ErrSolicitudRepetida means there is already an active request for that title.
var ErrSolicitudRepetida = errors.New("an active request for that title already exists")

// Solicitud is a content request made by an account.
type Solicitud struct {
	ID, CuentaID           int64
	Kind                   string
	TMDBID                 int64
	Titulo                 string
	Anio                   int
	Poster, Estado, Motivo string
	Creada, Actualizada    int64
	Temporadas             []int
}

const columnasSolicitud = `id, cuenta_id, kind, tmdb_id, titulo, COALESCE(anio, 0), COALESCE(poster, ''), estado, motivo, creada, actualizada, temporadas`

func escanearSolicitud(r escaneable) (Solicitud, error) {
	var x Solicitud
	var temp string
	err := r.Scan(&x.ID, &x.CuentaID, &x.Kind, &x.TMDBID, &x.Titulo, &x.Anio, &x.Poster, &x.Estado, &x.Motivo, &x.Creada, &x.Actualizada, &temp)
	if err != nil {
		return x, err
	}
	if temp != "" {
		for _, p := range strings.Split(temp, ",") {
			n, err := strconv.Atoi(p)
			if err != nil {
				return x, fmt.Errorf("seasons %q: %w", temp, err)
			}
			x.Temporadas = append(x.Temporadas, n)
		}
	}
	return x, nil
}

// textoTemporadas returns the canonical form: ascending, deduplicated, comma-separated.
func textoTemporadas(t []int) string {
	orden := append([]int(nil), t...)
	sort.Ints(orden)
	partes := []string{}
	for i, n := range orden {
		if i == 0 || n != orden[i-1] {
			partes = append(partes, strconv.Itoa(n))
		}
	}
	return strings.Join(partes, ",")
}

// SolicitudesActivas lists the non-rejected requests for a TMDB title, oldest first.
func (s *Store) SolicitudesActivas(kind string, tmdbID int64) ([]Solicitud, error) {
	return s.listarSolicitudes(`WHERE kind = ? AND tmdb_id = ? AND estado <> 'rechazada' ORDER BY creada, id`, kind, tmdbID)
}

// TemporadasEnBiblioteca returns, sorted, the seasons that have at least one episode with a file
// for the show identified by that TMDB id.
func (s *Store) TemporadasEnBiblioteca(tmdbID int64) ([]int, error) {
	filas, err := s.db.Query(`SELECT DISTINCT se.number FROM title t
		JOIN season se ON se.title_id = t.id
		JOIN episode e ON e.season_id = se.id
		JOIN file f ON f.episode_id = e.id
		WHERE t.kind = 'show' AND t.tmdb_id = ? AND t.meta_estado = ?
		ORDER BY se.number`, tmdbID, MetaIdentificado)
	if err != nil {
		return nil, fmt.Errorf("seasons in library: %w", err)
	}
	defer filas.Close()
	nums := []int{}
	for filas.Next() {
		var n int
		if err := filas.Scan(&n); err != nil {
			return nil, fmt.Errorf("seasons in library: %w", err)
		}
		nums = append(nums, n)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("seasons in library: %w", err)
	}
	return nums, nil
}

// CrearSolicitud inserts the request and returns its id. If an active one for the same title exists, it returns ErrSolicitudRepetida.
func (s *Store) CrearSolicitud(x Solicitud) (int64, error) {
	ahora := time.Now().Unix()
	res, err := s.db.Exec(`INSERT INTO solicitud(cuenta_id, kind, tmdb_id, titulo, anio, poster, estado, motivo, creada, actualizada, temporadas)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		x.CuentaID, x.Kind, x.TMDBID, x.Titulo, x.Anio, x.Poster, x.Estado, x.Motivo, ahora, ahora, textoTemporadas(x.Temporadas))
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return 0, fmt.Errorf("create request %s/%d: %w", x.Kind, x.TMDBID, ErrSolicitudRepetida)
		}
		return 0, fmt.Errorf("create request: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("create request: %w", err)
	}
	return id, nil
}

// SolicitudPorID finds a request by id.
func (s *Store) SolicitudPorID(id int64) (Solicitud, bool, error) {
	x, err := escanearSolicitud(s.db.QueryRow(`SELECT `+columnasSolicitud+` FROM solicitud WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Solicitud{}, false, nil
	}
	if err != nil {
		return Solicitud{}, false, fmt.Errorf("find request: %w", err)
	}
	return x, true, nil
}

// SolicitudActiva finds the active (non-rejected) request for a TMDB title.
func (s *Store) SolicitudActiva(kind string, tmdbID int64) (Solicitud, bool, error) {
	x, err := escanearSolicitud(s.db.QueryRow(`SELECT `+columnasSolicitud+` FROM solicitud
		WHERE kind = ? AND tmdb_id = ? AND estado <> 'rechazada'`, kind, tmdbID))
	if errors.Is(err, sql.ErrNoRows) {
		return Solicitud{}, false, nil
	}
	if err != nil {
		return Solicitud{}, false, fmt.Errorf("find active request: %w", err)
	}
	return x, true, nil
}

func (s *Store) listarSolicitudes(donde string, args ...any) ([]Solicitud, error) {
	filas, err := s.db.Query(`SELECT `+columnasSolicitud+` FROM solicitud `+donde, args...)
	if err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	defer filas.Close()
	lista := []Solicitud{}
	for filas.Next() {
		x, err := escanearSolicitud(filas)
		if err != nil {
			return nil, fmt.Errorf("list requests: %w", err)
		}
		lista = append(lista, x)
	}
	if err := filas.Err(); err != nil {
		return nil, fmt.Errorf("list requests: %w", err)
	}
	return lista, nil
}

// SolicitudesDeCuenta lists an account's requests, newest first.
func (s *Store) SolicitudesDeCuenta(cuentaID int64) ([]Solicitud, error) {
	return s.listarSolicitudes(`WHERE cuenta_id = ? ORDER BY creada DESC, id DESC`, cuentaID)
}

// SolicitudesPorEstado lists the requests in any of the given states.
func (s *Store) SolicitudesPorEstado(estados ...string) ([]Solicitud, error) {
	if len(estados) == 0 {
		return []Solicitud{}, nil
	}
	args := make([]any, len(estados))
	for i, e := range estados {
		args[i] = e
	}
	marcas := strings.TrimSuffix(strings.Repeat("?,", len(estados)), ",")
	return s.listarSolicitudes(`WHERE estado IN (`+marcas+`) ORDER BY creada, id`, args...)
}

// TituloPorTMDB returns the library's identified title with that TMDB id.
func (s *Store) TituloPorTMDB(kind string, tmdbID int64) (int64, bool, error) {
	var id int64
	err := s.db.QueryRow(`SELECT id FROM title WHERE kind = ? AND tmdb_id = ? AND meta_estado = ? LIMIT 1`,
		kind, tmdbID, MetaIdentificado).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("find title by TMDB: %w", err)
	}
	return id, true, nil
}

// CambiarEstadoSolicitud stores state and reason and updates the date, without validating the transition.
func (s *Store) CambiarEstadoSolicitud(id int64, estado, motivo string) error {
	_, err := s.db.Exec(`UPDATE solicitud SET estado = ?, motivo = ?, actualizada = ? WHERE id = ?`,
		estado, motivo, time.Now().Unix(), id)
	if err != nil {
		return fmt.Errorf("change request state: %w", err)
	}
	return nil
}
