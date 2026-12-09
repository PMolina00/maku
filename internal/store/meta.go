package store

import (
	"database/sql"
	"fmt"
	"time"
)

// Metadata identification states (meta_estado column).
const (
	MetaSinIntentar    = 0
	MetaIdentificado   = 1
	MetaNoEncontrado   = 2
	reintentoNoEncontr = 7 * 24 * time.Hour
)

// Meta is the TMDB metadata of a title. The description is stored in title.overview
// and the TMDB id in title.tmdb_id.
type Meta struct {
	TitleID     int64
	Estado      int // MetaSinIntentar | MetaIdentificado | MetaNoEncontrado
	Intento     time.Time
	TmdbID      int64
	Titulo      string // localized title
	Original    string
	Descripcion string
	Generos     string // comma-separated
	Nota        float64
	Anio        int
	Minutos     int
	PosterPath  string // TMDB path (e.g. /abc.jpg)
	FondoPath   string
	// ImagenesListas indicates that poster.jpg and fondo.jpg are already downloaded to disk.
	ImagenesListas bool
	Reparto        []Actor   // top-billed cast; empty if not requested
	ExtrasListas   bool      // the cast has already been requested
	ExtraIntento   time.Time // last attempt to request the extras
	Color          string    // dominant poster color (#rrggbb) or empty
}

// TitulosPendientes returns the titles to identify: never tried, not found more than 7 days
// ago, and identified with images not yet downloaded. It excludes unclassified titles.
func (s *Store) TitulosPendientes(ahora time.Time) ([]Title, error) {
	filas, err := s.db.Query(`SELECT id, library_id, kind, name, COALESCE(year,0) FROM title
		WHERE sin_clasificar=0 AND (meta_estado=0 OR (meta_estado=2 AND meta_intento<?) OR (meta_estado=1 AND meta_imgs=0))
		ORDER BY id`, ahora.Add(-reintentoNoEncontr).Unix())
	if err != nil {
		return nil, fmt.Errorf("query titles pending metadata: %w", err)
	}
	defer filas.Close()
	var res []Title
	for filas.Next() {
		var t Title
		if err := filas.Scan(&t.ID, &t.LibraryID, &t.Kind, &t.Name, &t.Year); err != nil {
			return nil, fmt.Errorf("read pending title: %w", err)
		}
		res = append(res, t)
	}
	return res, filas.Err()
}

// GuardarMeta stores the metadata and marks the title as identified (images not yet downloaded).
func (s *Store) GuardarMeta(m Meta, ahora time.Time) error {
	_, err := s.db.Exec(`UPDATE title SET meta_estado=1, meta_intento=?, meta_imgs=0, tmdb_id=?, meta_titulo=?, meta_original=?,
		overview=?, meta_generos=?, meta_nota=?, meta_anio=?, meta_minutos=?, meta_poster=?, meta_fondo=?, meta_color='' WHERE id=?`,
		ahora.Unix(), m.TmdbID, m.Titulo, m.Original, m.Descripcion, m.Generos, m.Nota, m.Anio, m.Minutos, m.PosterPath, m.FondoPath, m.TitleID)
	if err != nil {
		return fmt.Errorf("save metadata of title %d: %w", m.TitleID, err)
	}
	return nil
}

// MarcarNoEncontrado records that TMDB does not know the title; it is retried after 7 days.
func (s *Store) MarcarNoEncontrado(titleID int64, ahora time.Time) error {
	_, err := s.db.Exec(`UPDATE title SET meta_estado=2, meta_intento=? WHERE id=?`, ahora.Unix(), titleID)
	if err != nil {
		return fmt.Errorf("mark title %d not found: %w", titleID, err)
	}
	return nil
}

// MarcarImagenes records that the title's images are on disk.
func (s *Store) MarcarImagenes(titleID int64) error {
	if _, err := s.db.Exec(`UPDATE title SET meta_imgs=1 WHERE id=?`, titleID); err != nil {
		return fmt.Errorf("mark images of title %d: %w", titleID, err)
	}
	return nil
}

// LeerMeta returns a title's metadata (Estado 0 if never tried).
func (s *Store) LeerMeta(titleID int64) (Meta, error) {
	m := Meta{TitleID: titleID}
	var intento, imgs int64
	var tmdb sql.NullInt64
	var desc sql.NullString
	var reparto string
	var extra, extraInt int64
	err := s.db.QueryRow(`SELECT meta_estado, meta_intento, meta_imgs, tmdb_id, meta_titulo, meta_original, overview,
		meta_generos, meta_nota, meta_anio, meta_minutos, meta_poster, meta_fondo, meta_reparto, meta_extra_ok, meta_extra_intento, meta_color FROM title WHERE id=?`, titleID).
		Scan(&m.Estado, &intento, &imgs, &tmdb, &m.Titulo, &m.Original, &desc, &m.Generos, &m.Nota, &m.Anio, &m.Minutos, &m.PosterPath, &m.FondoPath, &reparto, &extra, &extraInt, &m.Color)
	if err != nil {
		return m, fmt.Errorf("read metadata of title %d: %w", titleID, err)
	}
	if intento > 0 {
		m.Intento = time.Unix(intento, 0)
	}
	m.TmdbID, m.Descripcion, m.ImagenesListas, m.Reparto = tmdb.Int64, desc.String, imgs == 1, leerReparto(reparto)
	m.ExtrasListas = extra == 1
	if extraInt > 0 {
		m.ExtraIntento = time.Unix(extraInt, 0)
	}
	return m, nil
}
