-- +goose Up
-- Signing in with an address and an authenticator app's code, no email
-- sent (MS04). Column order and types match the SQLite migration. Codes
-- refused there are counted apart from the second step's: anyone may try
-- an address there, and running out of tries must not close the email
-- link's second step to its owner. app_failed is those in the day since
-- app_since, app_in_a_row those since the last that worked.
ALTER TABLE second_step_failures ADD COLUMN app_since TIMESTAMPTZ;
ALTER TABLE second_step_failures ADD COLUMN app_failed BIGINT NOT NULL DEFAULT 0;
ALTER TABLE second_step_failures ADD COLUMN app_in_a_row BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE second_step_failures DROP COLUMN app_in_a_row;
ALTER TABLE second_step_failures DROP COLUMN app_failed;
ALTER TABLE second_step_failures DROP COLUMN app_since;
