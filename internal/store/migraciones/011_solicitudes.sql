CREATE TABLE solicitud (
  id INTEGER PRIMARY KEY,
  cuenta_id INTEGER NOT NULL REFERENCES cuenta(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('movie','show')),
  tmdb_id INTEGER NOT NULL,
  titulo TEXT NOT NULL, anio INTEGER, poster TEXT,
  estado TEXT NOT NULL DEFAULT 'pendiente'
    CHECK (estado IN ('pendiente','enviada','disponible','rechazada','fallida')),
  motivo TEXT NOT NULL DEFAULT '',
  creada INTEGER NOT NULL, actualizada INTEGER NOT NULL
);
CREATE UNIQUE INDEX solicitud_activa ON solicitud(kind, tmdb_id) WHERE estado <> 'rechazada';
