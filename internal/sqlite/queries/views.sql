-- name: CreateView :one
INSERT INTO views (name, type, definition) VALUES (@name, @type, @definition)
RETURNING id;

-- name: UpdateView :execrows
UPDATE views SET name = @name, type = @type, definition = @definition
WHERE id = @id;

-- name: GetView :one
SELECT id, name, type, definition FROM views WHERE id = @id;

-- name: ListViews :many
SELECT id, name, type, definition FROM views ORDER BY id;

-- name: DeleteView :execrows
DELETE FROM views WHERE id = @id;
