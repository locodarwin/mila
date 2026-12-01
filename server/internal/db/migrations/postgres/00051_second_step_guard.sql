-- +goose Up
-- Guards around the second step (MS04). Column order and types match the
-- SQLite migration.

-- When an admin or the server's command last reset someone's second step.
-- Until they set up a new one, or add a passkey after it, an email link
-- signs them in without a step: passkeys from before don't count as one.
CREATE TABLE second_step_resets (
    user_id  TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    reset_at TIMESTAMPTZ NOT NULL
);

-- Codes refused at the second step, across every stage: failed counts
-- those since the day's window began (since), at most 30 a day, and
-- in_a_row those since the last that worked, so the person is emailed
-- after five.
CREATE TABLE second_step_failures (
    user_id  TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    since    TIMESTAMPTZ NOT NULL,
    failed   BIGINT NOT NULL DEFAULT 0,
    in_a_row BIGINT NOT NULL DEFAULT 0
);

-- +goose Down
DROP TABLE second_step_failures;
DROP TABLE second_step_resets;
