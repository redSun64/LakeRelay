-- +goose Up
ALTER TABLE endpoints ADD COLUMN identity_secret_enc TEXT NOT NULL DEFAULT '';
-- +goose Down
ALTER TABLE endpoints DROP COLUMN identity_secret_enc;
