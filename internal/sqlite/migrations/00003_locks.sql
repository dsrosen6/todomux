-- Canvases and views can be locked, so that they aren't changed by accident.
-- What is there already starts unlocked. What is in the Trash keeps its lock.

-- +goose Up

ALTER TABLE canvases ADD COLUMN locked INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0, 1));

ALTER TABLE views ADD COLUMN locked INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0, 1));
