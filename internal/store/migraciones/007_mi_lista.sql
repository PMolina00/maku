-- My list: saved titles (maku had a single user at this point).
CREATE TABLE mi_lista (
  title_id INTEGER PRIMARY KEY REFERENCES title(id) ON DELETE CASCADE,
  alta INTEGER NOT NULL
);
