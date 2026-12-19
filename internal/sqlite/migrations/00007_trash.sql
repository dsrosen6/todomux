-- Deleted things go to the Trash. Every table gets deleted_at, when the
-- row was deleted (RFC 3339 UTC), null for what isn't in the Trash.
--
-- A thing in the Trash lends out its name, so names are unique only among
-- rows that aren't there. The old UNIQUE constraints can't be dropped, so
-- the tables are made anew. They also become AUTOINCREMENT: an ID is
-- never used again, so that one kept by a client, or in an undo, can't
-- come to mean something else once the Trash is emptied.
--
-- Views, unlike columns and tasks, are marked one by one when their
-- collection is deleted, as their names are freed with it:
-- with_collection tells them from those deleted before.
--
-- The new tables refer to each other by their new names, which the
-- renames carry over, and the old ones are dropped children first. So no
-- ON DELETE CASCADE fires, and all of it is one transaction.

-- +goose Up
CREATE TABLE new_collections (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL COLLATE NOCASE,
    title_name   TEXT    NOT NULL DEFAULT 'Title',
    defaults     TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(defaults)),
    created_name TEXT    NOT NULL DEFAULT 'Created',
    updated_name TEXT    NOT NULL DEFAULT 'Updated',
    body_name    TEXT    NOT NULL DEFAULT 'Notes',
    body_default TEXT    NOT NULL DEFAULT '',
    deleted_at   TEXT
);

CREATE TABLE new_columns (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    collection_id INTEGER NOT NULL REFERENCES new_collections (id) ON DELETE CASCADE,
    name          TEXT    NOT NULL COLLATE NOCASE,
    type          TEXT    NOT NULL,
    position      INTEGER NOT NULL,
    config        TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(config)),
    deleted_at    TEXT
);

CREATE TABLE new_tasks (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    collection_id INTEGER NOT NULL REFERENCES new_collections (id) ON DELETE CASCADE,
    title         TEXT    NOT NULL,
    data          TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(data)),
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL,
    body          TEXT    NOT NULL DEFAULT '',
    deleted_at    TEXT
);

CREATE TABLE new_views (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    name            TEXT    NOT NULL COLLATE NOCASE,
    type            TEXT    NOT NULL,
    definition      TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(definition)),
    deleted_at      TEXT,
    with_collection INTEGER NOT NULL DEFAULT 0 CHECK (with_collection IN (0, 1))
);

CREATE TABLE new_canvases (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL COLLATE NOCASE,
    layout     TEXT    NOT NULL CHECK (json_valid(layout)),
    deleted_at TEXT
);

INSERT INTO new_collections (id, name, title_name, defaults, created_name, updated_name, body_name, body_default)
SELECT id, name, title_name, defaults, created_name, updated_name, body_name, body_default FROM collections;
INSERT INTO new_columns (id, collection_id, name, type, position, config)
SELECT id, collection_id, name, type, position, config FROM columns;
INSERT INTO new_tasks (id, collection_id, title, data, created_at, updated_at, body)
SELECT id, collection_id, title, data, created_at, updated_at, body FROM tasks;
INSERT INTO new_views (id, name, type, definition)
SELECT id, name, type, definition FROM views;
INSERT INTO new_canvases (id, name, layout)
SELECT id, name, layout FROM canvases;

DROP TABLE tasks;
DROP TABLE columns;
DROP TABLE collections;
DROP TABLE views;
DROP TABLE canvases;

ALTER TABLE new_collections RENAME TO collections;
ALTER TABLE new_columns RENAME TO columns;
ALTER TABLE new_tasks RENAME TO tasks;
ALTER TABLE new_views RENAME TO views;
ALTER TABLE new_canvases RENAME TO canvases;

CREATE INDEX tasks_collection_id ON tasks (collection_id);
CREATE UNIQUE INDEX collections_name ON collections (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX columns_name ON columns (collection_id, name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX views_name ON views (name) WHERE deleted_at IS NULL;
CREATE UNIQUE INDEX canvases_name ON canvases (name) WHERE deleted_at IS NULL;

-- +goose Down
-- What is in the Trash goes for good. Task values, and views' and
-- canvases' references to it, stay behind.
DELETE FROM tasks WHERE deleted_at IS NOT NULL;
DELETE FROM columns WHERE deleted_at IS NOT NULL;
DELETE FROM collections WHERE deleted_at IS NOT NULL;
DELETE FROM views WHERE deleted_at IS NOT NULL;
DELETE FROM canvases WHERE deleted_at IS NOT NULL;

DROP INDEX collections_name;
DROP INDEX columns_name;
DROP INDEX views_name;
DROP INDEX canvases_name;

ALTER TABLE tasks DROP COLUMN deleted_at;
ALTER TABLE columns DROP COLUMN deleted_at;
ALTER TABLE collections DROP COLUMN deleted_at;
ALTER TABLE views DROP COLUMN with_collection;
ALTER TABLE views DROP COLUMN deleted_at;
ALTER TABLE canvases DROP COLUMN deleted_at;

CREATE UNIQUE INDEX collections_name ON collections (name);
CREATE UNIQUE INDEX columns_name ON columns (collection_id, name);
CREATE UNIQUE INDEX views_name ON views (name);
CREATE UNIQUE INDEX canvases_name ON canvases (name);
