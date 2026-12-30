-- +goose Up
ALTER TABLE connection_profiles ADD COLUMN kind TEXT NOT NULL DEFAULT 'mysql';
-- +goose Down
ALTER TABLE connection_profiles DROP COLUMN kind;
