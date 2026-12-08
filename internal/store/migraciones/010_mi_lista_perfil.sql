-- Mi lista por perfil. Las filas previas pasan al perfil 1. La versión anterior solo creaba el
-- perfil 1 al guardar progreso: si hay filas y no existe, se crea igual que entonces ('Principal'),
-- sin cuenta, para que la cuenta admin lo adopte al sembrarse (CrearCuenta adopta el primer
-- perfil sin cuenta).
INSERT OR IGNORE INTO profile(id, name) SELECT 1, 'Principal' WHERE EXISTS (SELECT 1 FROM mi_lista);
CREATE TABLE mi_lista_nueva (
  profile_id INTEGER NOT NULL REFERENCES profile(id) ON DELETE CASCADE,
  title_id INTEGER NOT NULL REFERENCES title(id) ON DELETE CASCADE,
  alta INTEGER NOT NULL,
  PRIMARY KEY (profile_id, title_id)
);
INSERT INTO mi_lista_nueva(profile_id, title_id, alta)
  SELECT 1, title_id, alta FROM mi_lista;
DROP TABLE mi_lista;
ALTER TABLE mi_lista_nueva RENAME TO mi_lista;
