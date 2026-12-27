-- +goose Up
CREATE TABLE mcp_apps (
 id TEXT PRIMARY KEY,
 workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 tool_id TEXT NOT NULL REFERENCES tools(id) ON DELETE CASCADE,
 config_json TEXT NOT NULL,
 revision INTEGER NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE INDEX mcp_apps_workspace ON mcp_apps(workspace_id, tool_id);
-- +goose Down
DROP TABLE mcp_apps;
