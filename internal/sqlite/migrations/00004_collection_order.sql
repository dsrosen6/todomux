-- Collections get an order of the user's own, as canvases have: they are
-- listed by position, lowest first. One in the Trash keeps its position, so
-- that it goes back to its place when it is restored. Those there already keep
-- the order they were shown in, which was that of their IDs.

-- +goose Up

ALTER TABLE collections ADD COLUMN position INTEGER NOT NULL DEFAULT 0;

UPDATE collections SET position = id;
