-- name: CreateTask :one
INSERT INTO tasks (collection_id, title, body, data, created_at, updated_at, position)
VALUES (@collection_id, @title, @body, @data, @created_at, @created_at,
    (SELECT coalesce(max(position), 0) + 1 FROM tasks WHERE collection_id = @collection_id))
RETURNING id;

-- CopyTask copies a task's row as it is stored, with its values in columns
-- that are in the Trash.
-- name: CopyTask :one
INSERT INTO tasks (collection_id, title, body, data, created_at, updated_at, position)
SELECT t.collection_id, t.title, t.body, t.data, @created_at, @created_at,
    (SELECT coalesce(max(o.position), 0) + 1 FROM tasks o WHERE o.collection_id = t.collection_id)
FROM tasks t WHERE t.id = @id
RETURNING id;

-- name: ListTasks :many
SELECT * FROM tasks
WHERE collection_id = @collection_id AND deleted_at IS NULL
ORDER BY position, id;

-- TaskOrder lists a collection's tasks, those in the Trash too.
-- name: TaskOrder :many
SELECT id FROM tasks WHERE collection_id = @collection_id ORDER BY position, id;

-- name: ListTrashedTasks :many
SELECT * FROM tasks
WHERE collection_id = @collection_id AND deleted_at IS NOT NULL
ORDER BY position, id;

-- name: GetTaskData :one
SELECT collection_id, data FROM tasks WHERE id = @id;

-- name: GetTaskPosition :one
SELECT position FROM tasks WHERE id = @id;

-- name: LastTaskPosition :one
SELECT CAST(coalesce(max(position), 0) AS INTEGER) FROM tasks WHERE collection_id = @collection_id;

-- ShiftTasks makes room for by tasks at the position from.
-- name: ShiftTasks :exec
UPDATE tasks SET position = position + @by WHERE collection_id = @collection_id AND position >= @from;

-- name: SetTaskPosition :exec
UPDATE tasks SET position = @position WHERE id = @id;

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
