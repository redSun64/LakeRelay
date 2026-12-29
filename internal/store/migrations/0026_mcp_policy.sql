-- +goose Up
ALTER TABLE connections ADD COLUMN tenant_policy TEXT NOT NULL DEFAULT '{}';
ALTER TABLE endpoints ADD COLUMN chart_export BOOLEAN NOT NULL DEFAULT FALSE;
-- +goose Down
ALTER TABLE endpoints DROP COLUMN chart_export;
ALTER TABLE connections DROP COLUMN tenant_policy;
