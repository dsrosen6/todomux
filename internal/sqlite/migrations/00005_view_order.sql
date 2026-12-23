-- Views get an order of the user's own within their collection, as canvases
-- and collections have: they are listed by position, lowest first. Positions
-- are counted over the views of all collections, so that every list of them
-- has one order. One in the Trash keeps its position, so that it goes back to
-- its place when it is restored. Those there already keep the order they were
-- shown in, which was that of their IDs.

-- +goose Up

ALTER TABLE views ADD COLUMN position INTEGER NOT NULL DEFAULT 0;

UPDATE views SET position = id;
