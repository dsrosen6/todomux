-- Each collection gets default values for new tasks (its default task).
-- defaults is a JSON object keyed by column ID as a string, each value
-- stored as in tasks.data, except that a Date column's relative default
-- is an object: {"day": "today"}.

-- +goose Up
ALTER TABLE collections ADD COLUMN defaults TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(defaults));

-- +goose Down
ALTER TABLE collections DROP COLUMN defaults;
