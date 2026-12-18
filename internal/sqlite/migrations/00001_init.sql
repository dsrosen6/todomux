-- The initial schema. Don't edit it: dev databases already ran it. Until
-- the first release each change is a new migration after this one; at that
-- release they are all squashed into one 00001, and from then on a shipped
-- migration is never edited.

-- +goose Up
CREATE TABLE collections (
    id   INTEGER PRIMARY KEY,
    name TEXT    NOT NULL UNIQUE COLLATE NOCASE
);

-- Custom columns only: Title and Done are real columns on tasks.
-- config holds type-specific settings: {"has_time": bool} for Date,
-- {"options": [{"id": n, "label": "..."}]} for Select and Multi-select.
CREATE TABLE columns (
    id            INTEGER PRIMARY KEY,
    collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    name          TEXT    NOT NULL COLLATE NOCASE,
    type          TEXT    NOT NULL,
    position      INTEGER NOT NULL,
    config        TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(config)),
    UNIQUE (collection_id, name)
);

-- data holds custom values as one JSON object keyed by column ID as a
-- string; an empty value is an absent key. Timestamps are RFC 3339 UTC.
CREATE TABLE tasks (
    id            INTEGER PRIMARY KEY,
    collection_id INTEGER NOT NULL REFERENCES collections (id) ON DELETE CASCADE,
    title         TEXT    NOT NULL,
    done          INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
    data          TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(data)),
    created_at    TEXT    NOT NULL,
    updated_at    TEXT    NOT NULL
);

CREATE INDEX tasks_collection_id ON tasks (collection_id);

-- A view's name and type are columns; everything else about it (sources,
-- and later filter, sorts, Number settings and column entries) is one JSON
-- object in definition, read and written whole.
CREATE TABLE views (
    id         INTEGER PRIMARY KEY,
    name       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    type       TEXT    NOT NULL,
    definition TEXT    NOT NULL DEFAULT '{}' CHECK (json_valid(definition))
);

-- layout is the canvas's layout tree as JSON, 'null' for a canvas with no
-- widgets.
CREATE TABLE canvases (
    id     INTEGER PRIMARY KEY,
    name   TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    layout TEXT    NOT NULL CHECK (json_valid(layout))
);
