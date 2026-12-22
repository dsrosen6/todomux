-- The schema of the first release. Don't edit it, or any migration that has
-- been in a release: databases already ran it. A change is a new migration.
--
-- In every table, deleted_at is when the row was deleted (RFC 3339 UTC),
-- null for what isn't in the Trash. A thing in the Trash lends out its
-- name, so names are unique only among rows that aren't there. The tables
-- are AUTOINCREMENT so that an ID is never used again: one kept by a
-- client, or in an undo, can't come to mean something else once the Trash
-- is emptied.

-- +goose Up

-- The built-in columns (Title, Created, Updated and the body) have only
-- their names here, and the body its default, the text new tasks start with.
--
-- defaults is what new tasks start with in custom columns: a JSON object
-- keyed by column ID as a string, each value stored as in tasks.data, except
-- that a Date column's relative default is an object: {"day": "today"}.
--
-- done_when is the check new views start with: a JSON object of a column's
-- ID and a status or category ID, like the one in a view's definition. {} is
-- none.
CREATE TABLE collections (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    name         TEXT    NOT NULL COLLATE NOCASE,
    title_name   TEXT    NOT NULL DEFAULT 'Title',
    defaults     TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(defaults)),
    created_name TEXT    NOT NULL DEFAULT 'Created',
    updated_name TEXT    NOT NULL DEFAULT 'Updated',
    body_name    TEXT    NOT NULL DEFAULT 'Notes',
    body_default TEXT    NOT NULL DEFAULT '',
    deleted_at   TEXT,
    done_when    TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(done_when))
);

CREATE UNIQUE INDEX collections_name ON collections (name) WHERE deleted_at IS NULL;

-- Custom columns only. config holds a type's own settings as a JSON object,
-- such as {"has_time": true} for a Date or the options of a Select.
CREATE TABLE columns (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    name          TEXT    NOT NULL COLLATE NOCASE,
    type          TEXT    NOT NULL,
    position      INTEGER NOT NULL,
    config        TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(config)),
    deleted_at    TEXT
);

CREATE UNIQUE INDEX columns_name ON columns (collection_id, name) WHERE deleted_at IS NULL;

-- data holds custom values as one JSON object keyed by column ID as a
-- string; an empty value is an absent key. Timestamps are RFC 3339 UTC.
CREATE TABLE tasks (
    id            INTEGER PRIMARY KEY AUTOINCREMENT,
    collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    title         TEXT    NOT NULL,
    data          TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(data)),
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL,
    body          TEXT    NOT NULL DEFAULT '',
    deleted_at    TEXT
);

CREATE INDEX tasks_collection_id ON tasks (collection_id);

-- A view's name and type are columns; everything else about it (its
-- collection, filter, sorts, column entries and so on) is one JSON object in
-- definition, read and written whole.
--
-- Views, unlike columns and tasks, are marked one by one when their
-- collection is deleted, as their names are freed with it: with_collection
-- tells them from those deleted before.
CREATE TABLE views (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    name            TEXT    NOT NULL COLLATE NOCASE,
    type            TEXT    NOT NULL,
    definition      TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(definition)),
    deleted_at      TEXT,
    with_collection INTEGER NOT NULL DEFAULT 0 CHECK (with_collection IN (0, 1))
);

CREATE UNIQUE INDEX views_name ON views (name) WHERE deleted_at IS NULL;

-- layout is the canvas's layout tree as JSON, 'null' for a canvas with no
-- widgets.
CREATE TABLE canvases (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL COLLATE NOCASE,
    layout     TEXT    NOT NULL CHECK (json_valid(layout)),
    deleted_at TEXT
);

CREATE UNIQUE INDEX canvases_name ON canvases (name) WHERE deleted_at IS NULL;
