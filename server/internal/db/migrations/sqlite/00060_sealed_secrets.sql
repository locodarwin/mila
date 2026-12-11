-- +goose Up
-- Webhook secrets, email-to-task address tokens and web push keys are kept
-- sealed with the data directory's secret.key, which Mila does to the ones
-- already here on its first start after this, row by row. An address is
-- found by its token's SHA-256 (hex) in token_hash, beside the sealed token,
-- which is only opened to show the address to its owner. token_hash is
-- empty for an address until Mila has sealed its token. Column order and
-- types match the Postgres migration.
ALTER TABLE inbound_addresses ADD COLUMN token_hash TEXT;
CREATE UNIQUE INDEX inbound_addresses_token_hash ON inbound_addresses (token_hash);

-- +goose Down
DROP INDEX inbound_addresses_token_hash;
ALTER TABLE inbound_addresses DROP COLUMN token_hash;
