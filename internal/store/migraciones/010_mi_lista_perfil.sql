-- My list per profile. Existing rows move to profile 1. The previous version only created
-- profile 1 when saving progress: if there are rows and it does not exist, it is created the
-- same way as back then ('Principal'), with no account, so that the admin account adopts it when
-- it is seeded (CrearCuenta adopts the first profile without an account).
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
