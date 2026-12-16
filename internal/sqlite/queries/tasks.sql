-- name: CreateTask :one
INSERT INTO tasks (collection_id, title, done, data, created_at, updated_at)
VALUES (@collection_id, @title, @done, @data, @created_at, @created_at)
RETURNING id;
