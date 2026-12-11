-- +goose Up
-- Who last wrote the name of a project, a status or a label. A task's own
-- words are in its history, but these names are shown with it too (in a
-- job `mila queue` gives an agent, say), so whoever wrote one is kept, to
-- be trusted or not as the task's writers are. The change log's last 30
-- days fill it in for names written before; older ones have no writer.
-- Column order and types match the Postgres migration.
CREATE TABLE name_writers (
    entity       TEXT NOT NULL,
    entity_id    TEXT NOT NULL,
    workspace_id TEXT NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      TEXT NOT NULL,
    written_at   TIMESTAMP NOT NULL,
    PRIMARY KEY (entity, entity_id)
);
CREATE INDEX name_writers_workspace ON name_writers (workspace_id);

INSERT INTO name_writers (entity, entity_id, workspace_id, user_id, written_at)
SELECT entity, entity_id, workspace_id, actor_id, created_at FROM (
    SELECT entity, entity_id, workspace_id, actor_id, created_at,
        ROW_NUMBER() OVER (PARTITION BY entity, entity_id ORDER BY seq DESC) AS n
    FROM change_log
    WHERE entity IN ('project', 'status', 'label') AND data LIKE '%"name":%'
) latest WHERE n = 1;

-- +goose Down
DROP TABLE name_writers;
