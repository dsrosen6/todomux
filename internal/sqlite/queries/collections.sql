-- name: CreateCollection :one
INSERT INTO collections (name) VALUES (@name)
RETURNING id, name, title_name, created_name, updated_name, defaults;

-- name: ListCollections :many
SELECT c.id, c.name, c.title_name, c.created_name, c.updated_name, c.defaults, count(t.id) AS task_count
FROM collections c
LEFT JOIN tasks t ON t.collection_id = c.id
GROUP BY c.id
ORDER BY c.id;

-- name: RenameCollection :execrows
UPDATE collections SET name = @name WHERE id = @id;

-- name: RenameBuiltIns :execrows
UPDATE collections
SET title_name = @title_name, created_name = @created_name, updated_name = @updated_name
WHERE id = @id;

-- name: DeleteCollection :execrows
DELETE FROM collections WHERE id = @id;

-- name: SetDefaults :execrows
UPDATE collections SET defaults = @defaults WHERE id = @id;
