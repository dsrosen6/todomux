-- name: CreateTask :one
INSERT INTO tasks (collection_id, title, done, data, created_at, updated_at)
VALUES (@collection_id, @title, @done, @data, @created_at, @created_at)
RETURNING id;

-- name: ListTasks :many
SELECT id, collection_id, title, done, data
FROM tasks
WHERE collection_id IN (sqlc.slice(collection_ids))
ORDER BY id;

-- name: GetTask :one
SELECT id, collection_id, title, done, data FROM tasks WHERE id = @id;

-- name: UpdateTask :execrows
UPDATE tasks SET title = @title, done = @done, data = @data, updated_at = @updated_at
WHERE id = @id;

-- name: DeleteTask :execrows
DELETE FROM tasks WHERE id = @id;
