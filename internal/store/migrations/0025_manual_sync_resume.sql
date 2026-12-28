-- +goose Up
ALTER TABLE sync_batches ADD COLUMN manual_resume TEXT NOT NULL DEFAULT '';
CREATE INDEX sync_resume_pending ON sync_batches(job_id) WHERE manual_resume <> '';
-- +goose Down
DROP INDEX sync_resume_pending;
ALTER TABLE sync_batches DROP COLUMN manual_resume;
