-- +goose Up
-- Email server profiles: the servers Mila sends email through (kind
-- sending) and the mailboxes email to task reads (kind receiving), set up by
-- an instance admin in Settings, Admin, Email. settings is the profile as
-- JSON, without its secret; secret is its password, or for a Microsoft
-- mailbox its sign-in, sealed with the data directory's key, or empty.
-- Which profile of each kind is in use is an instance setting. Not synced.
-- Column order and types match the SQLite migration.
CREATE TABLE email_servers (
    id         TEXT PRIMARY KEY,
    kind       TEXT NOT NULL,
    name       TEXT NOT NULL,
    settings   TEXT NOT NULL,
    secret     TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL
);
CREATE UNIQUE INDEX email_servers_name ON email_servers (kind, name);

-- +goose Down
DROP TABLE email_servers;
DELETE FROM instance_setting WHERE key IN ('email_sending_in_use', 'email_receiving_in_use') OR key LIKE 'inbound_position.%';
