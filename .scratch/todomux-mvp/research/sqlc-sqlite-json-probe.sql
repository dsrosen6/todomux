-- Probe for [Task: verify sqlc generate on SQLite JSON queries](../issues/10-verify-sqlc-sqlite-json.md).
-- sqlc v1.31.1, engine sqlite, modernc.org/sqlite v1.64.0, Go 1.27.5. All queries below generate, build, and return correct rows.

-- schema.sql
CREATE TABLE tasks (
  id            INTEGER PRIMARY KEY,
  collection_id INTEGER NOT NULL,
  title         TEXT    NOT NULL,
  done          INTEGER NOT NULL DEFAULT 0,
  data          TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(data))
);
CREATE INDEX tasks_priority ON tasks (json_extract(data, '$.priority'));

-- queries.sql
-- name: InsertTask :one
INSERT INTO tasks (collection_id, title, data) VALUES (@collection_id, @title, @data) RETURNING id;

-- name: TextEq :many
SELECT id FROM tasks WHERE data ->> @path = @value ORDER BY id;

-- name: NumberGt :many
SELECT id FROM tasks WHERE data ->> @path > CAST(@min AS REAL) ORDER BY id;

-- name: NumberGtUncast :many
SELECT id FROM tasks WHERE data ->> @path > @min ORDER BY id;

-- name: IsEmpty :many
SELECT id FROM tasks WHERE json_extract(data, @path) IS NULL ORDER BY id;

-- name: DateRange :many
SELECT id FROM tasks WHERE data ->> @path >= @from AND data ->> @path < @to ORDER BY id;

-- name: SelectIn :many
SELECT id FROM tasks t WHERE EXISTS (SELECT value FROM json_each(@opts) INTERSECT SELECT t.data ->> @path) ORDER BY id;

-- name: MultiAnyOf :many
SELECT id FROM tasks t WHERE EXISTS (SELECT value FROM json_each(t.data, @path) INTERSECT SELECT value FROM json_each(@want)) ORDER BY id;

-- name: MultiAllOf :many
SELECT id FROM tasks t WHERE NOT EXISTS (SELECT value FROM json_each(@want) EXCEPT SELECT value FROM json_each(t.data, @path)) ORDER BY id;

-- name: SortBy :many
SELECT id, data ->> @path AS sort_key FROM tasks WHERE collection_id IN (sqlc.slice('cids'))
ORDER BY sort_key IS NULL, sort_key, id;

-- name: SortByDesc :many
SELECT id, data ->> @path AS sort_key FROM tasks ORDER BY sort_key IS NULL, sort_key DESC, id;

-- name: Sum :one
SELECT CAST(coalesce(sum(data ->> @path), 0) AS REAL) AS total, count(*) AS n FROM tasks WHERE collection_id = @cid;

-- name: SetValue :exec
UPDATE tasks SET data = json_set(data, @path, json(@value)) WHERE id = @id;

-- name: RemoveValue :exec
UPDATE tasks SET data = json_remove(data, @path) WHERE id = @id;

-- KNOWN-BAD forms (do not use)
-- 1. Any alias on json_each -> generate error 'table alias "je" does not exist' (sqlc #1830):
--      EXISTS (SELECT 1 FROM json_each(t.data, @path) je WHERE je.value = @tag)
--      Bare `value` in a WHERE over json_each also fails: 'column "value" does not exist'.
-- 2. Params silently dropped (generates fine, @name left in SQL, binds NULL at runtime):
--      ORDER BY data ->> @path          (also with sqlc.arg(path) or ?)
--      @tag IN (SELECT value FROM json_each(...))
--      data ->> @path IN (sqlc.slice('opts'))   and   data ->> @path IN (SELECT value FROM json_each(@opts))
-- 3. Wrong results: `data ->> @path > @min` types @min as string; SQLite ranks every number below every
--      string, so a numeric compare returns nothing. Write CAST(@min AS REAL).
