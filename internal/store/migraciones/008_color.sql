-- Dominant poster colour (#rrggbb), computed once; '-' = the poster has no usable colour.
ALTER TABLE title ADD COLUMN meta_color TEXT NOT NULL DEFAULT '';
