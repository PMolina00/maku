package store

import (
	"database/sql"
	"fmt"
	"time"
)

// Estados de identificación de metadatos (columna meta_estado).
const (
	MetaSinIntentar    = 0
	MetaIdentificado   = 1
	MetaNoEncontrado   = 2
	reintentoNoEncontr = 7 * 24 * time.Hour
)

// Meta son los metadatos de TMDB de un título. La descripción se guarda en title.overview
// y el id de TMDB en title.tmdb_id.
type Meta struct {
	TitleID     int64
	Estado      int // MetaSinIntentar | MetaIdentificado | MetaNoEncontrado
	Intento     time.Time
	TmdbID      int64
	Titulo      string // título localizado
	Original    string
	Descripcion string
	Generos     string // separados por comas
	Nota        float64
	Anio        int
	Minutos     int
	PosterPath  string // ruta en TMDB (p. ej. /abc.jpg)
	FondoPath   string
	// ImagenesListas indica que poster.jpg y fondo.jpg ya están descargados en disco.
	ImagenesListas bool
	Reparto        []Actor   // primeros intérpretes; vacío si no se pidió
	ExtrasListas   bool      // el reparto ya se pidió
	ExtraIntento   time.Time // último intento de pedir los extras
	Color          string    // color dominante del póster (#rrggbb) o vacío
}

// TitulosPendientes devuelve los títulos que hay que identificar: nunca intentados, no
// encontrados hace más de 7 días e identificados con imágenes sin descargar. Excluye los sin clasificar.
func (s *Store) TitulosPendientes(ahora time.Time) ([]Title, error) {
	filas, err := s.db.Query(`SELECT id, library_id, kind, name, COALESCE(year,0) FROM title
		WHERE sin_clasificar=0 AND (meta_estado=0 OR (meta_estado=2 AND meta_intento<?) OR (meta_estado=1 AND meta_imgs=0))
		ORDER BY id`, ahora.Add(-reintentoNoEncontr).Unix())
	if err != nil {
		return nil, fmt.Errorf("consultar títulos pendientes de metadatos: %w", err)
	}
	defer filas.Close()
	var res []Title
	for filas.Next() {
		var t Title
		if err := filas.Scan(&t.ID, &t.LibraryID, &t.Kind, &t.Name, &t.Year); err != nil {
			return nil, fmt.Errorf("leer título pendiente: %w", err)
		}
		res = append(res, t)
	}
	return res, filas.Err()
}

// GuardarMeta guarda los metadatos y marca el título como identificado (imágenes aún sin descargar).
func (s *Store) GuardarMeta(m Meta, ahora time.Time) error {
	_, err := s.db.Exec(`UPDATE title SET meta_estado=1, meta_intento=?, meta_imgs=0, tmdb_id=?, meta_titulo=?, meta_original=?,
		overview=?, meta_generos=?, meta_nota=?, meta_anio=?, meta_minutos=?, meta_poster=?, meta_fondo=?, meta_color='' WHERE id=?`,
		ahora.Unix(), m.TmdbID, m.Titulo, m.Original, m.Descripcion, m.Generos, m.Nota, m.Anio, m.Minutos, m.PosterPath, m.FondoPath, m.TitleID)
	if err != nil {
		return fmt.Errorf("guardar metadatos del título %d: %w", m.TitleID, err)
	}
	return nil
}

// MarcarNoEncontrado registra que TMDB no conoce el título; se reintentará pasados 7 días.
func (s *Store) MarcarNoEncontrado(titleID int64, ahora time.Time) error {
	_, err := s.db.Exec(`UPDATE title SET meta_estado=2, meta_intento=? WHERE id=?`, ahora.Unix(), titleID)
	if err != nil {
		return fmt.Errorf("marcar título %d no encontrado: %w", titleID, err)
	}
	return nil
}

// MarcarImagenes registra que las imágenes del título ya están en disco.
func (s *Store) MarcarImagenes(titleID int64) error {
	if _, err := s.db.Exec(`UPDATE title SET meta_imgs=1 WHERE id=?`, titleID); err != nil {
		return fmt.Errorf("marcar imágenes del título %d: %w", titleID, err)
	}
	return nil
}

// LeerMeta devuelve los metadatos de un título (Estado 0 si no se han intentado).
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
		return m, fmt.Errorf("leer metadatos del título %d: %w", titleID, err)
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
