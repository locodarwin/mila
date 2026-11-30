-- +goose Up
-- A copy from one workspace into another (Settings, Import and export),
-- made by a job. request is what to copy, as JSON (syncer.CopyRequest),
-- and report what came of it. from_name and to_name keep the workspaces'
-- names, for the list once one is gone. status is queued, running, ready
-- or failed; error says why a failed one failed.
CREATE TABLE copies (
    id                TEXT PRIMARY KEY,
    user_id           TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    from_workspace_id TEXT REFERENCES workspaces (id) ON DELETE SET NULL,
    to_workspace_id   TEXT REFERENCES workspaces (id) ON DELETE SET NULL,
    from_name         TEXT NOT NULL,
    to_name           TEXT NOT NULL,
    request           TEXT NOT NULL,
    status            TEXT NOT NULL,
    report            TEXT NOT NULL DEFAULT '{}',
    error             TEXT,
    created_at        TIMESTAMPTZ NOT NULL,
    finished_at       TIMESTAMPTZ
);
CREATE INDEX copies_user ON copies (user_id, created_at);

-- +goose Down
DROP TABLE copies;
