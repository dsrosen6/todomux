-- name: CreateView :one
INSERT INTO views (name, type, definition, position)
VALUES (@name, @type, @definition, (SELECT coalesce(max(position), 0) + 1 FROM views))
RETURNING id;

-- name: UpdateView :execrows
UPDATE views SET name = @name, type = @type, definition = @definition
WHERE id = @id;

-- name: GetView :one
SELECT * FROM views WHERE id = @id AND deleted_at IS NULL;

-- name: ListViews :many
SELECT * FROM views WHERE deleted_at IS NULL ORDER BY position, id;

-- name: ViewOrder :many
SELECT id FROM views ORDER BY position, id;

-- name: SetViewPosition :exec
UPDATE views SET position = @position WHERE id = @id;

-- name: DeleteView :execrows
DELETE FROM views WHERE id = @id;

-- name: LockView :execrows
UPDATE views SET locked = @locked WHERE id = @id;

-- name: TrashView :execrows
UPDATE views SET deleted_at = @deleted_at, with_collection = @with_collection
WHERE id = @id AND deleted_at IS NULL;

-- name: RestoreView :execrows
UPDATE views SET name = @name, deleted_at = NULL, with_collection = 0
WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListTrashedViews :many
SELECT * FROM views WHERE deleted_at IS NOT NULL ORDER BY position, id;
