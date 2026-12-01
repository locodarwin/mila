-- +goose Up
-- A second step after the email link (MS04). Column order and types match
-- the Postgres migration.

-- What a person can use as their second step: an authenticator app (kind
-- app: secret is its TOTP key, sealed with the data directory's key, and
-- last_step the newest 30-second step a code was taken for, so no code
-- works twice) or a security key (kind key: a WebAuthn credential kept as
-- JSON, as passkeys are).
CREATE TABLE second_steps (
    id            TEXT PRIMARY KEY,
    user_id       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind          TEXT NOT NULL,
    name          TEXT NOT NULL,
    secret        TEXT NOT NULL DEFAULT '',
    last_step     BIGINT NOT NULL DEFAULT 0,
    credential_id BLOB UNIQUE,
    credential    TEXT NOT NULL DEFAULT '',
    created_at    TIMESTAMP NOT NULL,
    last_used_at  TIMESTAMP
);
CREATE INDEX second_steps_user ON second_steps (user_id);

-- Recovery codes: ten at a time, each works once; only a hash is kept.
CREATE TABLE recovery_codes (
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash  TEXT NOT NULL,
    created_at TIMESTAMP NOT NULL,
    used_at    TIMESTAMP,
    PRIMARY KEY (user_id, code_hash)
);

-- Between an email link and the second step: the browser holds the token
-- in a cookie only the second step's endpoints read; only its SHA-256 is
-- stored. It lasts minutes, works once and grants nothing else; tries
-- counts the codes given for it.
CREATE TABLE sign_in_steps (
    token_hash TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMP NOT NULL,
    expires_at TIMESTAMP NOT NULL,
    tries      BIGINT NOT NULL DEFAULT 0
);

-- When someone's days to set up a second step began, once this Mila
-- requires one of them, and when an admin last reminded them.
CREATE TABLE second_step_due (
    user_id     TEXT PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    since       TIMESTAMP NOT NULL,
    reminded_at TIMESTAMP
);

-- +goose Down
DROP TABLE second_step_due;
DROP TABLE sign_in_steps;
DROP TABLE recovery_codes;
DROP TABLE second_steps;
