-- Every task gets a body: free text of any length, shown as a built-in
-- Text column beside Title, Created and Updated. Only the column's name
-- and its default (the text new tasks start with) are stored on the
-- collection. A collection that already uses the name "Notes" (for
-- another built-in or a custom column) gets "Body" instead, and one that
-- uses both gets "Task body", so names stay unique.

-- +goose Up
ALTER TABLE tasks ADD COLUMN body TEXT NOT NULL DEFAULT '';
ALTER TABLE collections ADD COLUMN body_name TEXT NOT NULL DEFAULT 'Notes';
ALTER TABLE collections ADD COLUMN body_default TEXT NOT NULL DEFAULT '';

UPDATE collections
SET body_name = 'Body'
WHERE 'Notes' COLLATE NOCASE IN (title_name, created_name, updated_name)
   OR EXISTS (SELECT 1 FROM columns WHERE collection_id = collections.id AND name = 'Notes');

UPDATE collections
SET body_name = 'Task body'
WHERE body_name = 'Body'
  AND ('Body' COLLATE NOCASE IN (title_name, created_name, updated_name)
   OR EXISTS (SELECT 1 FROM columns WHERE collection_id = collections.id AND name = 'Body'));

-- +goose Down
ALTER TABLE collections DROP COLUMN body_default;
ALTER TABLE collections DROP COLUMN body_name;
ALTER TABLE tasks DROP COLUMN body;
