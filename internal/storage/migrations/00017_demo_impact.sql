-- +goose Up
ALTER TABLE impact_posts ADD COLUMN demo INTEGER NOT NULL DEFAULT 0 CHECK (demo IN (0,1));

-- +goose Down
ALTER TABLE impact_posts DROP COLUMN demo;
