-- Canvases get an order of the user's own: they are listed by position,
-- lowest first. One in the Trash keeps its position, so that it goes back to
-- its place when it is restored. Those there already keep the order they were
-- shown in, which was that of their IDs.

-- +goose Up

ALTER TABLE canvases ADD COLUMN position INTEGER NOT NULL DEFAULT 0;

UPDATE canvases SET position = id;
