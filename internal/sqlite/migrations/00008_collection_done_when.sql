-- Every collection gets a "Done when" of its own: the check new views start
-- with, as a JSON object of the column's ID and a status or category ID,
-- like the one in a view's definition. {} is none.
--
-- Existing collections keep what new views started with until now: the
-- Checkbox column named Done, else the first Checkbox column. One whose
-- only Checkbox columns are in the Trash gets the one that would be it if
-- they all came back: it isn't read until that column does.

-- +goose Up
ALTER TABLE collections ADD COLUMN done_when TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(done_when));

UPDATE collections
SET done_when = json_object('column', (
    SELECT c.id FROM columns c
    WHERE c.collection_id = collections.id AND c.type = 'checkbox'
    ORDER BY c.deleted_at IS NOT NULL, c.name <> 'Done', c.position, c.id
    LIMIT 1))
WHERE EXISTS (SELECT 1 FROM columns c WHERE c.collection_id = collections.id AND c.type = 'checkbox');

-- +goose Down
ALTER TABLE collections DROP COLUMN done_when;
