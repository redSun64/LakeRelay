-- +goose Up
CREATE TABLE users (
 id TEXT PRIMARY KEY, issuer TEXT NOT NULL, subject TEXT NOT NULL,
 name TEXT NOT NULL, email TEXT NOT NULL, platform INTEGER NOT NULL DEFAULT 0,
 disabled INTEGER NOT NULL DEFAULT 0, UNIQUE(issuer,subject)
);
CREATE TABLE workspace_members (
 workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 user_id TEXT NOT NULL REFERENCES users(id), role TEXT NOT NULL CHECK(role IN ('admin','developer')),
 PRIMARY KEY(workspace_id,user_id)
);
CREATE INDEX memberships_by_user ON workspace_members(user_id);
CREATE TABLE sessions(token TEXT PRIMARY KEY, data BYTEA NOT NULL, expiry BIGINT NOT NULL);
CREATE INDEX sessions_expiry ON sessions(expiry);
-- +goose Down
DROP TABLE sessions;
DROP TABLE workspace_members;
DROP TABLE users;
