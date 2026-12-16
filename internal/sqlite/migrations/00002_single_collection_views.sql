-- A view shows one collection. Views saved with several sources keep the
-- first, as "collection", and lose the sorts, column entries, top-level
-- filter conditions and Number column that refer to columns of any other
-- collection (or to the virtual Collection column, -3). Title (-2) and
-- Done (-1) are built in, so references to them stay. Filters saved before
-- this are flat: nested groups are left as they are. A subquery's result
-- loses its JSON subtype, hence json() around each.

-- +goose Up
UPDATE views
SET definition = json_remove(
    json_set(definition, '$.collection', json_extract(definition, '$.sources[0]')),
    '$.sources');

UPDATE views
SET definition = json_set(definition, '$.sorts', json((
    SELECT json_group_array(json(s.value))
    FROM json_each(views.definition, '$.sorts') AS s
    WHERE json_extract(s.value, '$.column') IN (-2, -1)
       OR json_extract(s.value, '$.column') IN (
           SELECT id FROM columns
           WHERE collection_id = json_extract(views.definition, '$.collection')))))
WHERE json_type(definition, '$.sorts') = 'array';

UPDATE views
SET definition = json_set(definition, '$.columns', json((
    SELECT json_group_array(json(e.value))
    FROM json_each(views.definition, '$.columns') AS e
    WHERE json_extract(e.value, '$.column') = -1
       OR json_extract(e.value, '$.column') IN (
           SELECT id FROM columns
           WHERE collection_id = json_extract(views.definition, '$.collection')))))
WHERE json_type(definition, '$.columns') = 'array';

UPDATE views
SET definition = json_set(definition, '$.filter.conditions', json((
    SELECT json_group_array(json(c.value))
    FROM json_each(views.definition, '$.filter.conditions') AS c
    WHERE json_type(c.value, '$.group') IS NOT NULL
       OR json_extract(c.value, '$.column') IN (-2, -1)
       OR json_extract(c.value, '$.column') IN (
           SELECT id FROM columns
           WHERE collection_id = json_extract(views.definition, '$.collection')))))
WHERE json_type(definition, '$.filter.conditions') = 'array';

UPDATE views
SET definition = json_remove(definition, '$.number.column')
WHERE json_extract(definition, '$.number.column') IS NOT NULL
  AND json_extract(definition, '$.number.column') NOT IN (
      SELECT id FROM columns
      WHERE collection_id = json_extract(views.definition, '$.collection'));

-- +goose Down
UPDATE views
SET definition = json_remove(
    json_set(definition, '$.sources', json_array(json_extract(definition, '$.collection'))),
    '$.collection');
