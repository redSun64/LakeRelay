-- +goose Up
CREATE TABLE connection_profiles (
 id TEXT PRIMARY KEY, workspace_id TEXT NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
 name TEXT NOT NULL, host TEXT NOT NULL, port INTEGER NOT NULL, username TEXT NOT NULL,
 encrypted_password TEXT NOT NULL, secret_ref TEXT NOT NULL, ssl_mode TEXT NOT NULL,
 UNIQUE(workspace_id,name)
);
ALTER TABLE connections ADD COLUMN profile_id TEXT NOT NULL DEFAULT '';
CREATE UNIQUE INDEX profile_database ON connections(workspace_id,profile_id,database) WHERE profile_id <> '';
ALTER TABLE tools ADD COLUMN database_grants TEXT NOT NULL DEFAULT '{}';
ALTER TABLE tool_versions ADD COLUMN database_grants TEXT NOT NULL DEFAULT '{}';
UPDATE tool_versions SET database_grants='null';
-- +goose Down
ALTER TABLE tool_versions DROP COLUMN database_grants;
ALTER TABLE tools DROP COLUMN database_grants;
DROP INDEX profile_database;
UPDATE connections SET encrypted_password=(SELECT encrypted_password FROM connection_profiles WHERE id=connections.profile_id),secret_ref=(SELECT secret_ref FROM connection_profiles WHERE id=connections.profile_id) WHERE profile_id <> '';
ALTER TABLE connections DROP COLUMN profile_id;
DROP TABLE connection_profiles;
