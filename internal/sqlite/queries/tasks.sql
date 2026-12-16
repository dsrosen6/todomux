-- name: CreateTask :one
INSERT INTO tasks (collection_id, title, body, data, created_at, updated_at)
VALUES (@collection_id, @title, @body, @data, @created_at, @created_at)
RETURNING id;

-- name: ListTasks :many
SELECT id, collection_id, title, data, created_at, updated_at, body
FROM tasks
WHERE collection_id = @collection_id
ORDER BY id;

-- name: GetTask :one
SELECT id, collection_id, title, data, created_at, updated_at, body FROM tasks WHERE id = @id;

-- name: UpdateTask :execrows
UPDATE tasks SET title = @title, body = @body, data = @data, updated_at = @updated_at
WHERE id = @id;

-- SetTaskData rewrites a task's values without touching updated_at: for
-- changes made by a column change, which don't count as updates.
-- name: SetTaskData :execrows
UPDATE tasks SET data = @data WHERE id = @id;

-- name: DeleteTask :execrows
DELETE FROM tasks WHERE id = @id;
