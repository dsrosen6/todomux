-- name: CreateTask :one
INSERT INTO tasks (collection_id, title, body, data, created_at, updated_at)
VALUES (@collection_id, @title, @body, @data, @created_at, @created_at)
RETURNING id;

-- name: ListTasks :many
SELECT * FROM tasks
WHERE collection_id = @collection_id AND deleted_at IS NULL
ORDER BY id;

-- name: ListTrashedTasks :many
SELECT * FROM tasks
WHERE collection_id = @collection_id AND deleted_at IS NOT NULL
ORDER BY id;

-- name: GetTaskData :one
SELECT collection_id, data FROM tasks WHERE id = @id;

-- name: GetTask :one
SELECT * FROM tasks
WHERE tasks.id = @id AND tasks.deleted_at IS NULL
  AND tasks.collection_id IN (SELECT c.id FROM collections c WHERE c.deleted_at IS NULL);

-- name: UpdateTask :execrows
UPDATE tasks SET title = @title, body = @body, data = @data, updated_at = @updated_at
WHERE id = @id;

-- SetTaskData rewrites a task's values without touching updated_at: for
-- changes made by a column change, which don't count as updates.
-- name: SetTaskData :execrows
UPDATE tasks SET data = @data WHERE id = @id;

-- name: DeleteTask :execrows
DELETE FROM tasks WHERE id = @id;

-- name: TrashTask :execrows
UPDATE tasks SET deleted_at = @deleted_at WHERE id = @id AND deleted_at IS NULL;

-- name: RestoreTask :execrows
UPDATE tasks SET deleted_at = NULL WHERE id = @id AND deleted_at IS NOT NULL;

-- name: ListTaskTrash :many
SELECT id, collection_id, title, deleted_at FROM tasks WHERE deleted_at IS NOT NULL ORDER BY id;
