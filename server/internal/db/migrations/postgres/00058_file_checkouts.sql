-- +goose Up
-- A file in Files can be checked out: while checked_out_by names someone,
-- only they add versions of it, delete it or delete its versions, until
-- they check it in or an owner or admin releases it. checked_out_at is
-- when it was checked out, set by the server. Column order and types
-- match the SQLite migration.
ALTER TABLE files ADD COLUMN checked_out_by TEXT REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE files ADD COLUMN checked_out_at TIMESTAMPTZ;

-- A notification about a file (a check-out released, or held a long
-- while) leads to it.
ALTER TABLE notifications ADD COLUMN file_id TEXT REFERENCES files (id) ON DELETE CASCADE;

-- When the holder of a check-out was last reminded of it: one reminder
-- for each check-out, so a check-out made after reminded_at is reminded
-- of again in its turn.
CREATE TABLE file_checkout_reminders (
    file_id     TEXT PRIMARY KEY REFERENCES files (id) ON DELETE CASCADE,
    reminded_at TIMESTAMPTZ NOT NULL
);

-- +goose Down
DROP TABLE file_checkout_reminders;
ALTER TABLE notifications DROP COLUMN file_id;
ALTER TABLE files DROP COLUMN checked_out_at;
ALTER TABLE files DROP COLUMN checked_out_by;
