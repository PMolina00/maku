package store

import "fmt"

// VideoPreparado is a prepared file with its first video stream.
type VideoPreparado struct {
	FileID   int64
	Path     string
	Duration float64
	Codec    string
	Height   int
}

// VideosPreparados returns the prepared files with their first video stream (excluding cover art).
func (s *Store) VideosPreparados() ([]VideoPreparado, error) {
	rows, err := s.db.Query(`SELECT f.id, f.path, f.duration, v.codec, v.height FROM file f
		JOIN stream v ON v.file_id=f.id AND v.type='v' AND v.codec NOT IN ('mjpeg','png')
		WHERE f.prepared_at IS NOT NULL AND v.idx=(SELECT MIN(idx) FROM stream
			WHERE file_id=f.id AND type='v' AND codec NOT IN ('mjpeg','png')) ORDER BY f.id`)
	if err != nil {
		return nil, fmt.Errorf("list prepared videos: %w", err)
	}
	defer rows.Close()
	var out []VideoPreparado
	for rows.Next() {
		var v VideoPreparado
		if err := rows.Scan(&v.FileID, &v.Path, &v.Duration, &v.Codec, &v.Height); err != nil {
			return nil, fmt.Errorf("read prepared video: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
