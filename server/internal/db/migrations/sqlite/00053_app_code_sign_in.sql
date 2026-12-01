-- +goose Up
-- Signing in with an address and an authenticator app's code, no email
-- sent, and a reset's end (MS04). Column order and types match the
-- Postgres migration.

-- Codes tried at sign-in with an app's code, by the address typed, with or
-- without an account there, so every address is answered with the same
-- work. Each try is counted before its code is checked, and a code that
-- works takes its count back: failed is those in the day since since, at
-- most 30, and in_a_row those since the last that worked, at most 5, which
-- hold back tries made in a burst. Apart from the second step's count, so a
-- stranger running out of tries here never closes the email link. Rows go
-- a day after their window began.
CREATE TABLE app_code_tries (
    email    TEXT PRIMARY KEY,
    since    TIMESTAMP NOT NULL,
    failed   BIGINT NOT NULL DEFAULT 0,
    in_a_row BIGINT NOT NULL DEFAULT 0
);

-- Wrong codes at signing in with an app's code, per person, however far
-- apart: wrong_in_a_row counts those since the last that worked, and the
-- fifth pauses the way (paused_at) until they sign in by email link,
-- passkey or the organization's button, or change their address. Tidying
-- leaves it alone, so a few wrong a day still add up.
CREATE TABLE app_code_people (
    user_id        TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    wrong_in_a_row BIGINT NOT NULL DEFAULT 0,
    paused_at      TIMESTAMP
);

-- When a reset ends, fixed as it is made: the days to set one up if this
-- Mila required a second step of the person then, otherwise 14. A reset
-- made before is given 14 days.
ALTER TABLE second_step_resets ADD COLUMN ends_at TIMESTAMP;
UPDATE second_step_resets SET ends_at = strftime('%Y-%m-%d %H:%M:%f', reset_at, '+14 days') || '+00:00';

-- +goose Down
ALTER TABLE second_step_resets DROP COLUMN ends_at;
DROP TABLE app_code_people;
DROP TABLE app_code_tries;
