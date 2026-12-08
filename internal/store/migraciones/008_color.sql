-- Color dominante del póster (#rrggbb), calculado una vez; '-' = el póster no tiene un color utilizable.
ALTER TABLE title ADD COLUMN meta_color TEXT NOT NULL DEFAULT '';
