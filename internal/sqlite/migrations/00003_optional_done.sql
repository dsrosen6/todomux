-- Only Title is built in. Done becomes an ordinary Checkbox column, and
-- a collection may rename its Title column.
--
-- Every collection gets a Checkbox column named Done (no custom column
-- could have that name before), placed before its other columns, as the
-- built-in Done was drawn first. Each done task gets a checked value in
-- it, and tasks.done goes.
--
-- In view definitions the built-in Done's ID, -1, becomes the new
-- column's ID wherever it appears as "column" (filter conditions at any
-- depth, sorts, column entries). Definitions are written compactly by
-- Go's encoding/json and SQLite's JSON functions; json() compacts them
-- again first, so a plain text replace of `"column":-1` followed by `,`
-- or `}` finds every reference. Done's column entry moves to the front
-- of the entries (it was always drawn first), and a view that listed
-- entries without Done gets one, so Done stays first. Every view checks
-- tasks off with the new column ("check").

-- +goose Up
ALTER TABLE collections ADD COLUMN title_name TEXT NOT NULL DEFAULT 'Title';

INSERT INTO columns (collection_id, name, type, position, config)
SELECT c.id, 'Done', 'checkbox',
       (SELECT coalesce(min(position), 1) - 1 FROM columns WHERE collection_id = c.id),
       '{}'
FROM collections c;

UPDATE tasks
SET data = json_set(data, '$."' || (
    SELECT id FROM columns
    WHERE collection_id = tasks.collection_id AND name = 'Done' AND type = 'checkbox') || '"', json('true'))
WHERE done = 1;

ALTER TABLE tasks DROP COLUMN done;

UPDATE views
SET definition = json_set(definition, '$.columns', json((
    SELECT json_group_array(json(entry)) FROM (
        SELECT coalesce((
            SELECT d.value FROM json_each(views.definition, '$.columns') AS d
            WHERE json_extract(d.value, '$.column') = -1), '{"column":-1}') AS entry,
            -1 AS place
        UNION ALL
        SELECT e.value, e.key FROM json_each(views.definition, '$.columns') AS e
        WHERE json_extract(e.value, '$.column') <> -1
        ORDER BY place))))
WHERE json_type(definition, '$.columns') = 'array';

UPDATE views
SET definition = (
    SELECT json_set(
        replace(replace(json(views.definition),
            '"column":-1,', '"column":' || done.id || ','),
            '"column":-1}', '"column":' || done.id || '}'),
        '$.check', json_object('column', done.id))
    FROM columns AS done
    WHERE done.collection_id = json_extract(views.definition, '$.collection')
      AND done.name = 'Done' AND done.type = 'checkbox')
WHERE EXISTS (
    SELECT 1 FROM columns AS done
    WHERE done.collection_id = json_extract(views.definition, '$.collection')
      AND done.name = 'Done' AND done.type = 'checkbox');

-- +goose Down
-- Done flags come back from each collection's Done column, if it still
-- has one. The column itself, and views' references to it, stay.
ALTER TABLE tasks ADD COLUMN done INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1));

UPDATE tasks
SET done = 1
WHERE json_extract(data, '$."' || (
    SELECT id FROM columns
    WHERE collection_id = tasks.collection_id AND name = 'Done' AND type = 'checkbox') || '"') = 1;

ALTER TABLE collections DROP COLUMN title_name;
