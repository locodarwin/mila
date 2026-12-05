-- +goose Up
-- A wiki page can be locked against accidents: while locked_by names
-- someone, nobody changes the page, moves it, deletes it or comments on it
-- until it is unlocked. Anyone who may edit the page may lock or unlock
-- it. locked_at is when it was locked. Column order and types match the
-- SQLite migration.
ALTER TABLE pages ADD COLUMN locked_by TEXT REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE pages ADD COLUMN locked_at TIMESTAMPTZ;

-- A page's history holds its locks and unlocks among its versions: event
-- is locked or unlocked for those (their body empty), and empty for a
-- version of the body.
ALTER TABLE page_versions ADD COLUMN event TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE page_versions DROP COLUMN event;
ALTER TABLE pages DROP COLUMN locked_at;
ALTER TABLE pages DROP COLUMN locked_by;
