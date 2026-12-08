-- Mi lista: títulos guardados (maku tiene un solo usuario).
CREATE TABLE mi_lista (
  title_id INTEGER PRIMARY KEY REFERENCES title(id) ON DELETE CASCADE,
  alta INTEGER NOT NULL
);
