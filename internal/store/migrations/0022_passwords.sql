-- +goose Up
CREATE TABLE local_passwords (
 user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
 password_hash TEXT NOT NULL
);
-- +goose Down
DROP TABLE local_passwords;
