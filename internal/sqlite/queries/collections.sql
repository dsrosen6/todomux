-- name: CreateCollection :one
INSERT INTO collections (name, position)
VALUES (@name, (SELECT coalesce(max(position), 0) + 1 FROM collections))
RETURNING id, name, title_name, created_name, updated_name, body_name, defaults, body_default;

-- name: ListCollections :many
SELECT c.id, c.name, c.title_name, c.created_name, c.updated_name, c.body_name, c.defaults, c.body_default, c.done_when, count(t.id) AS task_count
FROM collections c
LEFT JOIN tasks t ON t.collection_id = c.id AND t.deleted_at IS NULL
WHERE c.deleted_at IS NULL
GROUP BY c.id
ORDER BY c.position, c.id;

-- name: CollectionOrder :many
SELECT id FROM collections ORDER BY position, id;

-- name: SetCollectionPosition :exec
UPDATE collections SET position = @position WHERE id = @id;

-- name: RenameCollection :execrows
UPDATE collections SET name = @name WHERE id = @id;

-- name: RenameBuiltIns :execrows
UPDATE collections
SET title_name = @title_name, created_name = @created_name, updated_name = @updated_name,
    body_name = @body_name
WHERE id = @id;

-- name: DeleteCollection :execrows
DELETE FROM collections WHERE id = @id;

-- name: SetDefaults :execrows
UPDATE collections SET defaults = @defaults WHERE id = @id;

-- name: GetDefaults :one
SELECT defaults FROM collections WHERE id = @id;

-- name: SetBodyDefault :execrows
UPDATE collections SET body_default = @body_default WHERE id = @id;

-- name: SetDoneWhen :execrows
UPDATE collections SET done_when = @done_when WHERE id = @id;

-- name: TrashCollection :execrows
UPDATE collections SET deleted_at = @deleted_at WHERE id = @id AND deleted_at IS NULL;

-- name: RestoreCollection :execrows
UPDATE collections SET name = @name, deleted_at = NULL WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListCollectionTrash :many
SELECT c.id, c.name, c.deleted_at, count(t.id) AS task_count
FROM collections c
LEFT JOIN tasks t ON t.collection_id = c.id AND t.deleted_at IS NULL
WHERE c.deleted_at IS NOT NULL
GROUP BY c.id
ORDER BY c.id;
