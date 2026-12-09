package store

import "fmt"

// TitulosPorNombre lists all titles (without library) ordered by name.
func (s *Store) TitulosPorNombre() ([]Title, error) {
	rows, err := s.db.Query(`SELECT id, kind, name, COALESCE(year,0), sin_clasificar FROM title ORDER BY name COLLATE NOCASE, id`)
	if err != nil {
		return nil, fmt.Errorf("list titles: %w", err)
	}
	defer rows.Close()
	var out []Title
	for rows.Next() {
		var t Title
		if err := rows.Scan(&t.ID, &t.Kind, &t.Name, &t.Year, &t.SinClasificar); err != nil {
			return nil, fmt.Errorf("read title: %w", err)
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// FilesDeTitle returns the files of a movie.
func (s *Store) FilesDeTitle(titleID int64) ([]File, error) {
	return s.filesDonde(`title_id=?`, titleID)
}

// EpisodioConFile is an episode with its files (normally one).
type EpisodioConFile struct {
	Episode
	Files []File
}

// TemporadaConEpisodios is a season with its episodes in order.
type TemporadaConEpisodios struct {
	Season
	Episodios []EpisodioConFile
}

// TemporadasDeTitle returns the seasons of a show with episodes and files.
func (s *Store) TemporadasDeTitle(titleID int64) ([]TemporadaConEpisodios, error) {
	rows, err := s.db.Query(`SELECT id FROM season WHERE title_id=? ORDER BY number`, titleID)
	if err != nil {
		return nil, fmt.Errorf("list seasons of %d: %w", titleID, err)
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
			return nil, fmt.Errorf("list episodes of %d: %w", sid, err)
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
		return nil, fmt.Errorf("list files: %w", err)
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

// leerIDs consumes and closes rows that have a single id column.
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
			return nil, fmt.Errorf("read id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// TituloLista holds the title fields the home page needs, fetched in a single query.
type TituloLista struct {
	ID            int64
	Kind          string
	Nombre        string // title to display: the localized one if present, otherwise the base name
	Base          string // base name (folder or file)
	Original      string
	Anio          int
	Nota          float64
	Generos       string // separated by ", "
	Poster        bool   // poster and backdrop downloaded
	SinClasificar bool
	Alta          int64  // most recent mtime of its files (0 if none)
	Color         string // dominant poster color (#rrggbb) or empty
}

// TitulosLista lists all titles with their metadata and added date, ordered by name.
func (s *Store) TitulosLista() ([]TituloLista, error) {
	rows, err := s.db.Query(`SELECT t.id, t.kind, t.name, t.meta_titulo, t.meta_original, COALESCE(t.year,0), t.meta_anio,
		t.meta_nota, t.meta_generos, t.meta_imgs, t.sin_clasificar, t.meta_color,
		COALESCE((SELECT MAX(f.mtime) FROM file f WHERE f.title_id=t.id OR f.episode_id IN
			(SELECT e.id FROM episode e JOIN season s ON s.id=e.season_id WHERE s.title_id=t.id)), 0)
		FROM title t ORDER BY t.name COLLATE NOCASE, t.id`)
	if err != nil {
		return nil, fmt.Errorf("list titles with metadata: %w", err)
	}
	defer rows.Close()
	var out []TituloLista
	for rows.Next() {
		var t TituloLista
		var titulo string
		var anioMeta, imgs int
		if err := rows.Scan(&t.ID, &t.Kind, &t.Base, &titulo, &t.Original, &t.Anio, &anioMeta, &t.Nota, &t.Generos, &imgs, &t.SinClasificar, &t.Color, &t.Alta); err != nil {
			return nil, fmt.Errorf("read list title: %w", err)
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
