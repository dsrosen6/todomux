-- Tasks get an order of their own within their collection, in which a view
-- without sorts shows them: by position, lowest first. A new task goes last.
-- One in the Trash keeps its position, so that it goes back to its place when
-- it is restored. Those there already keep the order they were shown in,
-- which was that of their IDs.

-- +goose Up

ALTER TABLE tasks ADD COLUMN position INTEGER NOT NULL DEFAULT 0;

UPDATE tasks SET position = id;

-- For the end of a collection's order, which every new task asks for.
DROP INDEX tasks_collection_id;

CREATE INDEX tasks_position ON tasks (collection_id, position);
