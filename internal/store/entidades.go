package store

import "fmt"

// Library es una carpeta raíz de medios.
type Library struct {
	ID         int64
	Kind, Root string
}

// Title es una película o serie.
type Title struct {
	ID, LibraryID int64
	Kind, Name    string // Kind: movie | show
	Year          int
	// SinClasificar marca los títulos creados a partir de un archivo que naming no reconoció.
	SinClasificar bool
}

// Season es una temporada de una serie.
type Season struct{ ID, TitleID, Number int64 }

// Episode es un episodio de una temporada.
type Episode struct {
	ID, SeasonID, Number int64
	Name                 string
}

// File es un archivo de vídeo de un título (TitleID) o de un episodio (EpisodeID); solo uno no es 0.
type File struct {
	ID, TitleID, EpisodeID int64
	Path, Container        string
	Size, Mtime            int64
	Duration               float64
}

// Stream es una pista de un archivo; Type: v | a | s | att.
type Stream struct {
	ID, FileID, Idx                   int64
	Type, Codec, Profile, Lang, Title string
	Level, BitDepth, Channels, Height int
	Default, Forced                   bool
}

// anulable convierte 0 en NULL para claves foráneas opcionales.
func anulable(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func (s *Store) InsertarLibrary(l Library) (int64, error) {
	return s.insertar(`INSERT INTO library(kind, root) VALUES (?,?)`, l.Kind, l.Root)
}

func (s *Store) ObtenerLibrary(id int64) (Library, error) {
	l := Library{ID: id}
	if err := s.db.QueryRow(`SELECT kind, root FROM library WHERE id=?`, id).Scan(&l.Kind, &l.Root); err != nil {
		return l, fmt.Errorf("obtener library %d: %w", id, err)
	}
	return l, nil
}

func (s *Store) BorrarLibrary(id int64) error { return s.borrar("library", id) }

func (s *Store) InsertarTitle(t Title) (int64, error) {
	return s.insertar(`INSERT INTO title(library_id, kind, name, year) VALUES (?,?,?,?)`,
		t.LibraryID, t.Kind, t.Name, t.Year)
}

func (s *Store) ObtenerTitle(id int64) (Title, error) {
	t := Title{ID: id}
	err := s.db.QueryRow(`SELECT library_id, kind, name, COALESCE(year,0) FROM title WHERE id=?`, id).
		Scan(&t.LibraryID, &t.Kind, &t.Name, &t.Year)
	if err != nil {
		return t, fmt.Errorf("obtener title %d: %w", id, err)
	}
	return t, nil
}

func (s *Store) BorrarTitle(id int64) error { return s.borrar("title", id) }

func (s *Store) InsertarSeason(x Season) (int64, error) {
	return s.insertar(`INSERT INTO season(title_id, number) VALUES (?,?)`, x.TitleID, x.Number)
}

func (s *Store) ObtenerSeason(id int64) (Season, error) {
	x := Season{ID: id}
	if err := s.db.QueryRow(`SELECT title_id, number FROM season WHERE id=?`, id).Scan(&x.TitleID, &x.Number); err != nil {
		return x, fmt.Errorf("obtener season %d: %w", id, err)
	}
	return x, nil
}

func (s *Store) BorrarSeason(id int64) error { return s.borrar("season", id) }

func (s *Store) InsertarEpisode(e Episode) (int64, error) {
	return s.insertar(`INSERT INTO episode(season_id, number, name) VALUES (?,?,?)`, e.SeasonID, e.Number, e.Name)
}

func (s *Store) ObtenerEpisode(id int64) (Episode, error) {
	e := Episode{ID: id}
	err := s.db.QueryRow(`SELECT season_id, number, COALESCE(name,'') FROM episode WHERE id=?`, id).
		Scan(&e.SeasonID, &e.Number, &e.Name)
	if err != nil {
		return e, fmt.Errorf("obtener episode %d: %w", id, err)
	}
	return e, nil
}

func (s *Store) BorrarEpisode(id int64) error { return s.borrar("episode", id) }

func (s *Store) InsertarFile(f File) (int64, error) {
	return s.insertar(`INSERT INTO file(title_id, episode_id, path, size, mtime, duration, container) VALUES (?,?,?,?,?,?,?)`,
		anulable(f.TitleID), anulable(f.EpisodeID), f.Path, f.Size, f.Mtime, f.Duration, f.Container)
}

func (s *Store) ObtenerFile(id int64) (File, error) {
	f := File{ID: id}
	err := s.db.QueryRow(`SELECT COALESCE(title_id,0), COALESCE(episode_id,0), path, size, mtime, duration, COALESCE(container,'') FROM file WHERE id=?`, id).
		Scan(&f.TitleID, &f.EpisodeID, &f.Path, &f.Size, &f.Mtime, &f.Duration, &f.Container)
	if err != nil {
		return f, fmt.Errorf("obtener file %d: %w", id, err)
	}
	return f, nil
}

func (s *Store) BorrarFile(id int64) error { return s.borrar("file", id) }

func (s *Store) InsertarStream(x Stream) (int64, error) {
	return s.insertar(`INSERT INTO stream(file_id, idx, type, codec, profile, level, bit_depth, channels, lang, title, "default", forced) VALUES (?,?,?,?,?,?,?,?,?,?,?,?)`,
		x.FileID, x.Idx, x.Type, x.Codec, x.Profile, x.Level, x.BitDepth, x.Channels, x.Lang, x.Title, x.Default, x.Forced)
}

func (s *Store) ObtenerStream(id int64) (Stream, error) {
	x := Stream{ID: id}
	err := s.db.QueryRow(`SELECT file_id, idx, type, COALESCE(codec,''), COALESCE(profile,''), COALESCE(level,0), COALESCE(bit_depth,0), COALESCE(channels,0), COALESCE(lang,''), COALESCE(title,''), "default", forced FROM stream WHERE id=?`, id).
		Scan(&x.FileID, &x.Idx, &x.Type, &x.Codec, &x.Profile, &x.Level, &x.BitDepth, &x.Channels, &x.Lang, &x.Title, &x.Default, &x.Forced)
	if err != nil {
		return x, fmt.Errorf("obtener stream %d: %w", id, err)
	}
	return x, nil
}

func (s *Store) BorrarStream(id int64) error { return s.borrar("stream", id) }
