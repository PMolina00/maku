CREATE UNIQUE INDEX library_root_uq ON library(root);
CREATE UNIQUE INDEX title_uq ON title(library_id, kind, name, year);
CREATE UNIQUE INDEX season_uq ON season(title_id, number);
CREATE UNIQUE INDEX episode_uq ON episode(season_id, number);
