-- A Date column can show its past dates as overdue: {"overdue": true} in its
-- config, beside has_time. Nothing stored changes, as a column without it has
-- it off. The migration is here so that a todomux from before it, which would
-- drop the setting when it saves the column, refuses the database.

-- +goose Up
