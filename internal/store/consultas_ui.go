package store

import "fmt"

// TitulosPorNombre lista todos los títulos (sin biblioteca) ordenados por nombre.
func (s *Store) TitulosPorNombre() ([]Title, error) {
	rows, err := s.db.Query(`SELECT id, kind, name, COALESCE(year,0), sin_clasificar FROM title ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, fmt.Errorf("listar títulos: %w", err)
	}
	defer rows.Close()
	var out []Title
	for rows.Next() {
		var t Title
		if err := rows.Scan(&t.ID, &t.Kind, &t.Name, &t.Year, &t.SinClasificar); err != nil {
			return nil, fmt.Errorf("leer título: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// FilesDeTitle devuelve los files de una película.
func (s *Store) FilesDeTitle(titleID int64) ([]File, error) {
	return s.filesDonde(`title_id=?`, titleID)
}

// EpisodioConFile es un episodio con sus files (normalmente uno).
type EpisodioConFile struct {
	Episode
	Files []File
}

// TemporadaConEpisodios es una temporada con sus episodios ordenados.
type TemporadaConEpisodios struct {
	Season
	Episodios []EpisodioConFile
}

// TemporadasDeTitle devuelve las temporadas de una serie con episodios y files.
func (s *Store) TemporadasDeTitle(titleID int64) ([]TemporadaConEpisodios, error) {
	rows, err := s.db.Query(`SELECT id FROM season WHERE title_id=? ORDER BY number`, titleID)
	if err != nil {
		return nil, fmt.Errorf("listar temporadas de %d: %w", titleID, err)
	}
	ids, err := leerIDs(rows)
	if err != nil {
		return nil, err
	}
	var out []TemporadaConEpisodios
	for _, sid := range ids {
		ss, err := s.ObtenerSeason(sid)
		if err != nil {
			return nil, err
		}
		rows, err := s.db.Query(`SELECT id FROM episode WHERE season_id=? ORDER BY number`, sid)
		if err != nil {
			return nil, fmt.Errorf("listar episodios de %d: %w", sid, err)
		}
		eids, err := leerIDs(rows)
		if err != nil {
			return nil, err
		}
		t := TemporadaConEpisodios{Season: ss}
		for _, eid := range eids {
			e, err := s.ObtenerEpisode(eid)
			if err != nil {
				return nil, err
			}
			fs, err := s.filesDonde(`episode_id=?`, eid)
			if err != nil {
				return nil, err
			}
			t.Episodios = append(t.Episodios, EpisodioConFile{Episode: e, Files: fs})
		}
		out = append(out, t)
	}
	return out, nil
}

func (s *Store) filesDonde(cond string, id int64) ([]File, error) {
	rows, err := s.db.Query(`SELECT id FROM file WHERE `+cond+` ORDER BY path`, id)
	if err != nil {
		return nil, fmt.Errorf("listar files: %w", err)
	}
	ids, err := leerIDs(rows)
	if err != nil {
		return nil, err
	}
	var out []File
	for _, fid := range ids {
		f, err := s.ObtenerFile(fid)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, nil
}

// leerIDs consume y cierra rows con una sola columna id.
func leerIDs(rows interface {
	Next() bool
	Scan(...any) error
	Close() error
	Err() error
}) ([]int64, error) {
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("leer id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// TituloLista son los campos de un título que necesita la portada, traídos en una sola consulta.
type TituloLista struct {
	ID            int64
	Kind          string
	Nombre        string // título a mostrar: el localizado si existe, si no el nombre base
	Base          string // nombre base (carpeta o archivo)
	Original      string
	Anio          int
	Nota          float64
	Generos       string // separados por ", "
	Poster        bool   // hay póster y fondo descargados
	SinClasificar bool
	Alta          int64  // mtime más reciente de sus archivos (0 si no tiene)
	Color         string // color dominante del póster (#rrggbb) o vacío
}

// TitulosLista lista todos los títulos con sus metadatos y su fecha de alta, ordenados por nombre.
func (s *Store) TitulosLista() ([]TituloLista, error) {
	rows, err := s.db.Query(`SELECT t.id, t.kind, t.name, t.meta_titulo, t.meta_original, COALESCE(t.year,0), t.meta_anio,
		t.meta_nota, t.meta_generos, t.meta_imgs, t.sin_clasificar, t.meta_color,
		COALESCE((SELECT MAX(f.mtime) FROM file f WHERE f.title_id=t.id OR f.episode_id IN
			(SELECT e.id FROM episode e JOIN season s ON s.id=e.season_id WHERE s.title_id=t.id)), 0)
		FROM title t ORDER BY t.name COLLATE NOCASE, t.id`)
	if err != nil {
		return nil, fmt.Errorf("listar títulos con metadatos: %w", err)
	}
	defer rows.Close()
	var out []TituloLista
	for rows.Next() {
		var t TituloLista
		var titulo string
		var anioMeta, imgs int
		if err := rows.Scan(&t.ID, &t.Kind, &t.Base, &titulo, &t.Original, &t.Anio, &anioMeta, &t.Nota, &t.Generos, &imgs, &t.SinClasificar, &t.Color, &t.Alta); err != nil {
			return nil, fmt.Errorf("leer título de la lista: %w", err)
		}
		t.Nombre = t.Base
		if titulo != "" {
			t.Nombre = titulo
		}
		if anioMeta > 0 {
			t.Anio = anioMeta
		}
		t.Poster = imgs == 1
		out = append(out, t)
	}
	return out, rows.Err()
}
