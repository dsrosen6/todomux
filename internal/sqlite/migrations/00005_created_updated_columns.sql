-- Every collection gets two built-in columns beside Title, Created and
-- Updated, showing tasks' created_at and updated_at. Like Title, only
-- their names are stored. A collection that already uses one of the
-- names (for its Title or a custom column) gets "Created at" or
-- "Updated at" instead, so names stay unique.

-- +goose Up
ALTER TABLE collections ADD COLUMN created_name TEXT NOT NULL DEFAULT 'Created';
ALTER TABLE collections ADD COLUMN updated_name TEXT NOT NULL DEFAULT 'Updated';

UPDATE collections
SET created_name = 'Created at'
WHERE title_name = 'Created' COLLATE NOCASE
   OR EXISTS (SELECT 1 FROM columns WHERE collection_id = collections.id AND name = 'Created');

UPDATE collections
SET updated_name = 'Updated at'
WHERE title_name = 'Updated' COLLATE NOCASE
   OR EXISTS (SELECT 1 FROM columns WHERE collection_id = collections.id AND name = 'Updated');

-- +goose Down
ALTER TABLE collections DROP COLUMN updated_name;
ALTER TABLE collections DROP COLUMN created_name;
