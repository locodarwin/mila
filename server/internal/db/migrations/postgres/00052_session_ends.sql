-- +goose Up
-- When a session ends at the latest, however it is used (MS04). Column
-- order and types match the SQLite migration. A sign-in with the
-- organization ends 7 days after it, and a desktop app's sign-in made from
-- one ends with it: ends_at comes with the desktop code that carries it.
ALTER TABLE sessions ADD COLUMN ends_at TIMESTAMPTZ;
ALTER TABLE desktop_codes ADD COLUMN ends_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE desktop_codes DROP COLUMN ends_at;
ALTER TABLE sessions DROP COLUMN ends_at;
