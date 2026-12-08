CREATE TABLE library (
  id INTEGER PRIMARY KEY, kind TEXT NOT NULL, root TEXT NOT NULL
);
CREATE TABLE title (
  id INTEGER PRIMARY KEY,
  library_id INTEGER NOT NULL REFERENCES library(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('movie','show')),
  name TEXT NOT NULL, year INTEGER, sort TEXT, tmdb_id INTEGER,
  overview TEXT, poster TEXT
);
CREATE TABLE season (
  id INTEGER PRIMARY KEY,
  title_id INTEGER NOT NULL REFERENCES title(id) ON DELETE CASCADE,
  number INTEGER NOT NULL
);
CREATE TABLE episode (
  id INTEGER PRIMARY KEY,
  season_id INTEGER NOT NULL REFERENCES season(id) ON DELETE CASCADE,
  number INTEGER NOT NULL, name TEXT
);
CREATE TABLE file (
  id INTEGER PRIMARY KEY,
  title_id INTEGER REFERENCES title(id) ON DELETE CASCADE,
  episode_id INTEGER REFERENCES episode(id) ON DELETE CASCADE,
  path TEXT NOT NULL UNIQUE, size INTEGER NOT NULL DEFAULT 0, mtime INTEGER NOT NULL DEFAULT 0,
  duration REAL NOT NULL DEFAULT 0, container TEXT, prepared_at INTEGER, optimized_path TEXT,
  CHECK ((title_id IS NULL) <> (episode_id IS NULL))
);
CREATE TABLE stream (
  id INTEGER PRIMARY KEY,
  file_id INTEGER NOT NULL REFERENCES file(id) ON DELETE CASCADE,
  idx INTEGER NOT NULL, type TEXT NOT NULL CHECK (type IN ('v','a','s','att')),
  codec TEXT, profile TEXT, level INTEGER, bit_depth INTEGER, channels INTEGER,
  lang TEXT, title TEXT, "default" INTEGER NOT NULL DEFAULT 0, forced INTEGER NOT NULL DEFAULT 0,
  external_path TEXT
);
CREATE TABLE keyframes (
  file_id INTEGER PRIMARY KEY REFERENCES file(id) ON DELETE CASCADE, blob BLOB NOT NULL
);
CREATE TABLE profile (
  id INTEGER PRIMARY KEY, name TEXT NOT NULL, color TEXT, audio_langs TEXT, sub_langs TEXT,
  sub_mode TEXT NOT NULL DEFAULT 'off' CHECK (sub_mode IN ('off','forced','always')),
  quality TEXT NOT NULL DEFAULT 'auto' CHECK (quality IN ('auto','max','remote')), theme TEXT
);
CREATE TABLE progress (
  profile_id INTEGER NOT NULL REFERENCES profile(id) ON DELETE CASCADE,
  file_id INTEGER NOT NULL REFERENCES file(id) ON DELETE CASCADE,
  position REAL NOT NULL DEFAULT 0, duration REAL NOT NULL DEFAULT 0,
  watched INTEGER NOT NULL DEFAULT 0, updated_at INTEGER NOT NULL,
  PRIMARY KEY (profile_id, file_id)
);
CREATE TABLE track_choice (
  profile_id INTEGER NOT NULL REFERENCES profile(id) ON DELETE CASCADE,
  title_id INTEGER NOT NULL REFERENCES title(id) ON DELETE CASCADE,
  audio_lang TEXT, sub_lang TEXT, PRIMARY KEY (profile_id, title_id)
);
CREATE TABLE device (id TEXT PRIMARY KEY, caps_json TEXT NOT NULL, seen_at INTEGER NOT NULL);
CREATE TABLE auth_session (hash TEXT PRIMARY KEY, exp INTEGER NOT NULL);
