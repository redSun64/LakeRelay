-- +goose Up
ALTER TABLE endpoints ADD COLUMN tenant_mapping TEXT NOT NULL DEFAULT '{}';
-- +goose Down
ALTER TABLE endpoints DROP COLUMN tenant_mapping;
