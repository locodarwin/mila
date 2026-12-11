-- +goose Up
-- A sign-in link asked for from a browser that holds the account's device
-- cookie (one it signed in on before) keeps that cookie's hash here, and
-- each such browser has an allowance of links of its own, apart from the
-- links anyone else asks for the address (device_hash empty), so a
-- stranger asking over and over can't use up the person's. Column order
-- and types match the Postgres migration.
ALTER TABLE magic_links ADD COLUMN device_hash TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE magic_links DROP COLUMN device_hash;
