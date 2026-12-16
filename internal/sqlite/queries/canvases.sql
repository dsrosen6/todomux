-- name: CreateCanvas :one
INSERT INTO canvases (name, layout) VALUES (@name, @layout)
RETURNING id;

-- name: UpdateCanvas :execrows
UPDATE canvases SET name = @name, layout = @layout WHERE id = @id;

-- name: DeleteCanvas :execrows
DELETE FROM canvases WHERE id = @id;

-- name: GetCanvas :one
SELECT id, name, layout FROM canvases WHERE id = @id;

-- name: ListCanvases :many
SELECT id, name, layout FROM canvases ORDER BY id;
