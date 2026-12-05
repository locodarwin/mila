-- +goose Up
-- Bots: an account that is clearly not a person. It has a name and a
-- picture, belongs to workspaces as a member or guest, and acts only
-- through API tokens its owner makes; it never signs in. kind is person or
-- bot; owner_id is the person who made it, or was given it; bot_since is
-- when it became one (made as a bot, or an account turned into one). A bot
-- keeps a reserved address under .invalid in email, which nothing sends to
-- or shows, so email stays unique and required for people.
ALTER TABLE users ADD COLUMN kind TEXT NOT NULL DEFAULT 'person';
ALTER TABLE users ADD COLUMN owner_id TEXT REFERENCES users (id);
ALTER TABLE users ADD COLUMN bot_since TIMESTAMP;
CREATE INDEX users_owner ON users (owner_id);

-- What an API token reaches: every workspace its person is in, now and
-- later (all_workspaces), or the workspaces listed here, which its owner
-- can change without a new secret. A token that reached one workspace
-- keeps reaching just that one. Column order and types match the Postgres
-- migration.
CREATE TABLE api_token_workspaces (
    token_id     TEXT NOT NULL REFERENCES api_tokens (id) ON DELETE CASCADE,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    PRIMARY KEY (token_id, workspace_id)
);
CREATE INDEX api_token_workspaces_workspace ON api_token_workspaces (workspace_id);
ALTER TABLE api_tokens ADD COLUMN all_workspaces BOOLEAN NOT NULL DEFAULT TRUE;
INSERT INTO api_token_workspaces (token_id, workspace_id)
SELECT id, workspace_id FROM api_tokens WHERE workspace_id IS NOT NULL;
UPDATE api_tokens SET all_workspaces = FALSE WHERE workspace_id IS NOT NULL;
ALTER TABLE api_tokens DROP COLUMN workspace_id;

-- +goose Down
ALTER TABLE api_tokens ADD COLUMN workspace_id TEXT REFERENCES workspaces (id) ON DELETE CASCADE;
UPDATE api_tokens SET workspace_id = (
    SELECT MIN(w.workspace_id) FROM api_token_workspaces w WHERE w.token_id = api_tokens.id
) WHERE NOT all_workspaces;
-- A token that reached chosen workspaces and now none would read as one
-- for every workspace without its column: it stops instead.
UPDATE api_tokens SET revoked_at = CURRENT_TIMESTAMP
WHERE NOT all_workspaces AND workspace_id IS NULL AND revoked_at IS NULL;
ALTER TABLE api_tokens DROP COLUMN all_workspaces;
DROP TABLE api_token_workspaces;
DROP INDEX users_owner;
ALTER TABLE users DROP COLUMN bot_since;
ALTER TABLE users DROP COLUMN owner_id;
ALTER TABLE users DROP COLUMN kind;
