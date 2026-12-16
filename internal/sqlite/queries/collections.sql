-- name: CreateCollection :one
INSERT INTO collections (name) VALUES (@name)
RETURNING id, name;

-- name: ListCollections :many
SELECT c.id, c.name, count(t.id) AS task_count
FROM collections c
LEFT JOIN tasks t ON t.collection_id = c.id
GROUP BY c.id
ORDER BY c.id;

-- name: RenameCollection :execrows
UPDATE collections SET name = @name WHERE id = @id;

-- name: DeleteCollection :execrows
DELETE FROM collections WHERE id = @id;
