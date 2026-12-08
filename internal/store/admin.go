package store

import "fmt"

// ResumenBiblioteca son los recuentos que muestra la página de administración.
type ResumenBiblioteca struct {
	Peliculas, Series, SinClasificar int64
	Temporadas, Episodios            int64
	Archivos, Preparados, ConSubs    int64 // ConSubs: archivos con alguna pista de subtítulos
	Duracion                         float64
	Bytes                            int64
}

// ResumenBiblioteca cuenta títulos, temporadas, episodios y archivos de la base.
func (s *Store) ResumenBiblioteca() (r ResumenBiblioteca, err error) {
	err = s.db.QueryRow(`SELECT
		COALESCE(SUM(sin_clasificar=0 AND kind='movie'),0), COALESCE(SUM(sin_clasificar=0 AND kind='show'),0),
		COALESCE(SUM(sin_clasificar=1),0) FROM title`).Scan(&r.Peliculas, &r.Series, &r.SinClasificar)
	if err == nil {
		err = s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM season), (SELECT COUNT(*) FROM episode),
			COUNT(*), COALESCE(SUM(prepared_at IS NOT NULL),0), COALESCE(SUM(duration),0), COALESCE(SUM(size),0),
			COALESCE(SUM(EXISTS(SELECT 1 FROM stream WHERE file_id=file.id AND type='s')),0) FROM file`).
			Scan(&r.Temporadas, &r.Episodios, &r.Archivos, &r.Preparados, &r.Duracion, &r.Bytes, &r.ConSubs)
	}
	if err != nil {
		return r, fmt.Errorf("resumen de la biblioteca: %w", err)
	}
	return r, nil
}

// ResumenMeta son los recuentos de metadatos; NoEncontrados lista los títulos que TMDB no conoce.
type ResumenMeta struct {
	Identificados, ConImagenes, Pendientes int64
	SeriesCompletas, SeriesTotal           int64   // series identificadas con todos sus episodios con datos de TMDB
	NoEncontrados                          []Title // solo ID, Name y Year
}

// ResumenMeta cuenta los títulos por estado de identificación (sin los sin clasificar).
func (s *Store) ResumenMeta() (r ResumenMeta, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(SUM(meta_estado=1),0), COALESCE(SUM(meta_estado=1 AND meta_imgs=1),0),
		COALESCE(SUM(meta_estado=0),0) FROM title WHERE sin_clasificar=0`).Scan(&r.Identificados, &r.ConImagenes, &r.Pendientes)
	if err != nil {
		return r, fmt.Errorf("resumen de metadatos: %w", err)
	}
	err = s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(NOT EXISTS (SELECT 1 FROM episode e JOIN season se ON se.id=e.season_id
		WHERE se.title_id=title.id AND e.ep_meta=0)),0) FROM title WHERE sin_clasificar=0 AND kind='show' AND meta_estado=1`).
		Scan(&r.SeriesTotal, &r.SeriesCompletas)
	if err != nil {
		return r, fmt.Errorf("resumen de episodios: %w", err)
	}
	filas, err := s.db.Query(`SELECT id, name, COALESCE(year,0) FROM title WHERE sin_clasificar=0 AND meta_estado=2
		ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return r, fmt.Errorf("listar títulos no encontrados: %w", err)
	}
	defer filas.Close()
	for filas.Next() {
		var t Title
		if err := filas.Scan(&t.ID, &t.Name, &t.Year); err != nil {
			return r, fmt.Errorf("leer título no encontrado: %w", err)
		}
		r.NoEncontrados = append(r.NoEncontrados, t)
	}
	return r, filas.Err()
}
