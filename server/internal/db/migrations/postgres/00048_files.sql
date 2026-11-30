-- +goose Up
-- Files: a workspace's own folders and files, and each project's, in one
-- tree. project_id null is Workspace Files, which guests never see; a
-- project's are its Files tab. A file's bytes are its versions, the
-- newest live one its current; old ones stay until deleted. A task or a
-- page links to a file (task_files, page_files) and shows its newest
-- version. A folder or file whose folder is purged goes to the top.
CREATE TABLE folders (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    project_id   TEXT REFERENCES projects (id) ON DELETE CASCADE,
    parent_id    TEXT REFERENCES folders (id) ON DELETE SET NULL,
    name         TEXT NOT NULL,
    made_by      TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    deleted_at   TIMESTAMPTZ,
    clocks       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX folders_workspace ON folders (workspace_id);
CREATE INDEX folders_parent ON folders (parent_id);

CREATE TABLE files (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    project_id   TEXT REFERENCES projects (id) ON DELETE CASCADE,
    folder_id    TEXT REFERENCES folders (id) ON DELETE SET NULL,
    name         TEXT NOT NULL,
    uploaded_by  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    deleted_at   TIMESTAMPTZ,
    clocks       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX files_workspace ON files (workspace_id);
CREATE INDEX files_folder ON files (folder_id);

CREATE TABLE file_versions (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    file_id      TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    number       BIGINT NOT NULL,
    mime         TEXT NOT NULL,
    size         BIGINT NOT NULL,
    storage_key  TEXT NOT NULL,
    uploaded_by  TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    deleted_at   TIMESTAMPTZ,
    clocks       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX file_versions_file ON file_versions (file_id);
CREATE INDEX file_versions_workspace ON file_versions (workspace_id);

CREATE TABLE task_files (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    task_id      TEXT NOT NULL REFERENCES tasks (id) ON DELETE CASCADE,
    file_id      TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    added_by     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    deleted_at   TIMESTAMPTZ,
    clocks       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX task_files_task ON task_files (task_id);
CREATE INDEX task_files_file ON task_files (file_id);

CREATE TABLE page_files (
    id           TEXT PRIMARY KEY,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    page_id      TEXT NOT NULL REFERENCES pages (id) ON DELETE CASCADE,
    file_id      TEXT NOT NULL REFERENCES files (id) ON DELETE CASCADE,
    added_by     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    deleted_at   TIMESTAMPTZ,
    clocks       TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL,
    updated_at   TIMESTAMPTZ NOT NULL
);
CREATE INDEX page_files_page ON page_files (page_id);
CREATE INDEX page_files_file ON page_files (file_id);

-- +goose Down
DROP TABLE page_files;
DROP TABLE task_files;
DROP TABLE file_versions;
DROP TABLE files;
DROP TABLE folders;
