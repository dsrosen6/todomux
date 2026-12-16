-- name: CreateColumn :one
INSERT INTO columns (collection_id, name, type, position, config)
VALUES (
    @collection_id, @name, @type,
    (SELECT coalesce(max(position), 0) + 1 FROM columns WHERE collection_id = @collection_id),
    @config
)
RETURNING id;

-- name: GetColumn :one
SELECT id, collection_id, name, type, position, config FROM columns WHERE id = @id;

-- name: ListColumns :many
SELECT id, collection_id, name, type, position, config
FROM columns
WHERE collection_id IN (sqlc.slice(collection_ids))
ORDER BY collection_id, position, id;

-- name: UpdateColumn :execrows
UPDATE columns SET name = @name, type = @type, config = @config WHERE id = @id;

-- name: DeleteColumn :execrows
DELETE FROM columns WHERE id = @id;

-- name: ClearColumnValues :exec
UPDATE tasks SET data = json_remove(data, @path) WHERE collection_id = @collection_id;
