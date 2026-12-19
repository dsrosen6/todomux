-- name: CreateColumn :one
INSERT INTO columns (collection_id, name, type, position, config)
VALUES (
    @collection_id, @name, @type,
    (SELECT coalesce(max(position), 0) + 1 FROM columns WHERE collection_id = @collection_id),
    @config
)
RETURNING id;

-- name: GetColumn :one
SELECT * FROM columns
WHERE columns.id = @id AND columns.deleted_at IS NULL
  AND columns.collection_id IN (SELECT c.id FROM collections c WHERE c.deleted_at IS NULL);

-- name: ListColumns :many
SELECT * FROM columns
WHERE collection_id = @collection_id AND deleted_at IS NULL
ORDER BY position, id;

-- name: ListTrashedColumnIDs :many
SELECT id FROM columns WHERE collection_id = @collection_id AND deleted_at IS NOT NULL;

-- name: UpdateColumn :execrows
UPDATE columns SET name = @name, type = @type, config = @config WHERE id = @id;

-- name: DeleteColumn :one
DELETE FROM columns WHERE id = @id
RETURNING collection_id;

-- name: ClearColumnValues :exec
UPDATE tasks SET data = json_remove(data, @path) WHERE collection_id = @collection_id;

-- name: DropColumnDefault :exec
UPDATE collections SET defaults = json_remove(defaults, @path) WHERE collections.id = @collection_id;

-- DropColumnDoneWhen clears a collection's check if it names the column.
-- name: DropColumnDoneWhen :exec
UPDATE collections SET done_when = '{}'
WHERE collections.id = @collection_id AND json_extract(done_when, '$.column') = CAST(@column_id AS INTEGER);

-- name: TrashColumn :execrows
UPDATE columns SET deleted_at = @deleted_at WHERE id = @id AND deleted_at IS NULL;

-- name: RestoreColumn :execrows
UPDATE columns SET name = @name, deleted_at = NULL WHERE id = @id AND deleted_at IS NOT NULL;

-- ListColumnTrash counts, for each column in the Trash, the tasks with a
-- value in it.
-- name: ListColumnTrash :many
SELECT c.id, c.collection_id, c.name, c.deleted_at,
    (SELECT count(*) FROM tasks t
     WHERE t.collection_id = c.collection_id AND t.deleted_at IS NULL
       AND json_type(t.data, '$."' || c.id || '"') IS NOT NULL) AS task_count
FROM columns c
WHERE c.deleted_at IS NOT NULL
ORDER BY c.id;
