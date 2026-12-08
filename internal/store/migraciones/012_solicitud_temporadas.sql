ALTER TABLE solicitud ADD COLUMN temporadas TEXT NOT NULL DEFAULT '';
DROP INDEX solicitud_activa;
CREATE UNIQUE INDEX solicitud_activa ON solicitud(kind, tmdb_id, temporadas) WHERE estado <> 'rechazada';
