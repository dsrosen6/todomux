-- name: CreateCanvas :one
INSERT INTO canvases (name, layout) VALUES (@name, @layout)
RETURNING id;

-- name: UpdateCanvas :execrows
UPDATE canvases SET name = @name, layout = @layout WHERE id = @id;

-- name: DeleteCanvas :execrows
DELETE FROM canvases WHERE id = @id;

-- name: GetCanvas :one
SELECT * FROM canvases WHERE id = @id AND deleted_at IS NULL;

-- name: ListCanvases :many
SELECT * FROM canvases WHERE deleted_at IS NULL ORDER BY id;

-- name: TrashCanvas :execrows
UPDATE canvases SET deleted_at = @deleted_at WHERE id = @id AND deleted_at IS NULL;

-- name: RestoreCanvas :execrows
UPDATE canvases SET name = @name, deleted_at = NULL WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListTrashedCanvases :many
SELECT * FROM canvases WHERE deleted_at IS NOT NULL ORDER BY id;
